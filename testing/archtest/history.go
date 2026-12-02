package archtest

import (
	"archive/tar"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

func baseReference(root string) (string, error) {
	ref := os.Getenv("GORAZANA_ARCHTEST_BASE")
	if ref == "" {
		cmd := exec.Command("git", "merge-base", "HEAD", "origin/main")
		cmd.Dir = root
		raw, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("API comparison needs full history or GORAZANA_ARCHTEST_BASE: %w", err)
		}
		ref = strings.TrimSpace(string(raw))
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\n\r\x00") {
		return "", fmt.Errorf("invalid API base reference")
	}
	cmd := exec.Command("git", "rev-parse", "--verify", ref+"^{commit}")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("API base %s unavailable (fetch its history): %w", ref, err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func historicalSnapshots(root, ref string) (map[string]string, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", ref, "--", "testing/archtest/api")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, name := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.HasSuffix(name, ".txt") {
			continue
		}
		show := exec.Command("git", "show", ref+":"+name)
		show.Dir = root
		content, err := show.Output()
		if err != nil {
			return nil, err
		}
		result[strings.TrimPrefix(name, "testing/archtest/api/")] = string(content)
	}
	return result, nil
}

func historicalFile(root, ref, name string) ([]byte, bool, error) {
	if !filepath.IsLocal(name) {
		return nil, false, fmt.Errorf("historical path must be module-relative")
	}
	name = filepath.ToSlash(name)
	list := exec.Command("git", "ls-tree", "-z", ref, "--", name)
	list.Dir = root
	raw, err := list.Output()
	if err != nil {
		return nil, false, err
	}
	if len(raw) == 0 {
		return nil, false, nil
	}
	show := exec.Command("git", "show", ref+":"+name)
	show.Dir = root
	raw, err = show.Output()
	return raw, err == nil, err
}

func historicalPolicy(root, ref string) (surfacePolicy, bool, error) {
	raw, exists, err := historicalFile(root, ref, "testing/archtest/api/policy.json")
	if err != nil || !exists {
		return surfacePolicy{}, exists, err
	}
	var policy surfacePolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return policy, true, err
	}
	return policy, true, nil
}

var fullCoreReleaseTag = regexp.MustCompile(`^v0\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var recordedCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func validateFreezePin(root, base string, policy surfacePolicy) error {
	if !fullCoreReleaseTag.MatchString(policy.FreezeRef) || !strings.HasSuffix(policy.FreezeRef, ".0") || !recordedCommit.MatchString(policy.FreezeSHA) {
		return fmt.Errorf("freeze requires a full v0.MINOR.0 tag and its full recorded freeze_sha")
	}
	cmd := exec.Command("git", "rev-parse", "--verify", "refs/tags/"+policy.FreezeRef+"^{commit}")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("freeze tag %s is unavailable: %w", policy.FreezeRef, err)
	}
	if strings.TrimSpace(string(raw)) != policy.FreezeSHA {
		return fmt.Errorf("freeze tag no longer resolves to recorded commit %s", policy.FreezeSHA)
	}
	cmd = exec.Command("git", "merge-base", "--is-ancestor", policy.FreezeSHA, base)
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("freeze commit is not an ancestor of comparison base %s", base)
	}
	return nil
}

func latestReleaseTag(root, base string) (string, error) {
	cmd := exec.Command("git", "tag", "--merged", base, "--list", "v0.*.*")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return "", err
	}
	latest := ""
	for _, ref := range strings.Fields(string(raw)) {
		if fullCoreReleaseTag.MatchString(ref) && (latest == "" || semver.Compare(ref, latest) > 0) {
			latest = ref
		}
	}
	if latest == "" {
		return "", fmt.Errorf("frozen API comparison needs the latest reachable v0.MINOR.PATCH release tag")
	}
	return latest, nil
}

func loadHistorical(root, ref string) ([]*packages.Package, string, error) {
	dir, err := os.MkdirTemp("", "gorazana-archtest-api-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command("git", "archive", "--format=tar", ref)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err = cmd.Start(); err != nil {
		return nil, "", err
	}
	extractErr := extractArchive(stdout, dir)
	waitErr := cmd.Wait()
	if extractErr != nil {
		return nil, "", extractErr
	}
	if waitErr != nil {
		return nil, "", waitErr
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadTypes | packages.NeedModule, Dir: dir, Env: append(os.Environ(), "GOWORK=off")}, "./...")
	if err != nil {
		return nil, "", err
	}
	module := ""
	for _, p := range pkgs {
		for _, e := range p.Errors {
			return nil, "", fmt.Errorf("historical API %s: %s", ref, e)
		}
		if p.Module != nil && p.Module.Dir == dir {
			module = p.Module.Path
		}
	}
	if module == "" {
		return nil, "", fmt.Errorf("historical module path unavailable")
	}
	return pkgs, module, nil
}

func extractArchive(reader io.Reader, dir string) (result error) {
	defer func() {
		// A tar EOF can precede Git's final record padding. Consume the whole
		// pipe, even after a rejected entry, so Git can exit before cmd.Wait.
		_, err := io.Copy(io.Discard, reader)
		if result == nil && err != nil {
			result = fmt.Errorf("drain historical archive: %w", err)
		}
	}()
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(header.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe archive path %s", header.Name)
		}
		filename := filepath.Join(dir, name)
		switch header.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(filename, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
				return err
			}
			file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_EXCL, os.FileMode(header.Mode)&0777)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(file, tarReader)
			closeErr := file.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			// Archives may contain fixture links; only links that remain within this
			// extracted revision are accepted, never arbitrary host paths.
			target := filepath.Clean(filepath.Join(filepath.Dir(name), filepath.FromSlash(header.Linkname)))
			if !filepath.IsLocal(target) {
				return fmt.Errorf("unsafe archive link %s", header.Name)
			}
			if err = os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
				return err
			}
			if err = os.Symlink(header.Linkname, filename); err != nil {
				return err
			}
		}
	}
}
