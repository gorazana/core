package moduleops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// The catalogue source (catalogue plan section 4, "Distribution"). In the
// starter repository catalogue/ is the catalogue. A product does not carry
// it: module:add fetches the starter release its modules.lock.json records
// (or --from <git-url>#<ref>) into storage/framework/catalogue/<ref>/ with a
// partial, sparse Git fetch: only the index, the profiles and the chosen
// module folders are checked out, and Git downloads only their files.

// CatalogueCache is where fetched catalogues live below the product root
// (storage/ is ignored by Git).
const CatalogueCache = "storage/framework/catalogue"

var (
	gitRefPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	unsafeRefPath = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

// GitSource splits "<git url>#<ref>". ok is false for a plain path.
func GitSource(from string) (url, ref string, ok bool) {
	index := strings.LastIndex(from, "#")
	if index <= 0 {
		return "", "", false
	}
	return from[:index], from[index+1:], true
}

func validGitSource(url, ref string) error {
	switch {
	case url == "" || strings.HasPrefix(url, "-") || strings.ContainsAny(url, "\n\r\x00"):
		return fmt.Errorf("catalogue source %q is not a Git URL", url)
	case !gitRefPattern.MatchString(ref) || strings.Contains(ref, ".."):
		return fmt.Errorf("catalogue ref %q is not a tag, branch or commit name", ref)
	}
	return nil
}

// hasCatalogue reports whether root holds an in-repository catalogue.
func hasCatalogue(root string) bool {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(catalogue.IndexFile)))
	return err == nil && info.Mode().IsRegular()
}

// CatalogueRoot resolves where module:add reads catalogue modules: a source
// root holding go.mod and catalogue/. from is "" (this repository's
// catalogue/, else the lock's recorded source), a checkout path, or
// "<git url>#<ref>". folders chooses, from the index, the module keys whose
// folders a fetch checks out; it is not called for a local catalogue.
// fetched is nil for a local catalogue; for a fetch it names the URL, the
// ref asked for and the commit it resolved to.
func CatalogueRoot(ctx context.Context, product, from string, lock *catalogue.Lock, folders func(catalogue.Index) ([]string, error)) (root string, fetched *catalogue.LockSource, err error) {
	url, ref, git := GitSource(from)
	switch {
	case git:
	case from != "":
		root, err := filepath.Abs(from)
		if err != nil {
			return "", nil, err
		}
		if !hasCatalogue(root) {
			return "", nil, fmt.Errorf("--from %s holds no %s", from, catalogue.IndexFile)
		}
		return root, nil, nil
	case hasCatalogue(product):
		root, err := filepath.Abs(product)
		return root, nil, err
	case lock == nil || lock.Source.URL == "" || lock.Source.Ref == "":
		return "", nil, errors.New("this product holds no catalogue/ and modules.lock.json records no starter source; pass --from <starter checkout> or --from <git url>#<ref>")
	default:
		url, ref = lock.Source.URL, lock.Source.Ref
		root, commit, err := FetchCatalogue(ctx, product, url, ref, folders)
		if err != nil {
			return "", nil, fmt.Errorf("%w\n(the starter release modules.lock.json records; pass --from <starter checkout> or --from <git url>#<ref> to use another)", err)
		}
		return root, &catalogue.LockSource{URL: url, Ref: ref, Commit: commit}, nil
	}
	root, commit, err := FetchCatalogue(ctx, product, url, ref, folders)
	if err != nil {
		return "", nil, err
	}
	return root, &catalogue.LockSource{URL: url, Ref: ref, Commit: commit}, nil
}

// FetchCatalogue checks out the index and profiles of the starter release at
// url and ref, then the folders of the modules folders chooses, into the
// product's catalogue cache, and returns that checkout's root. The fetch is
// shallow and partial (blob:none): files outside the sparse checkout are
// never downloaded. An existing cache for the ref is fetched again, so a
// moved branch is followed; a tag or commit gives the same files.
func FetchCatalogue(ctx context.Context, product, url, ref string, folders func(catalogue.Index) ([]string, error)) (string, string, error) {
	if err := validGitSource(url, ref); err != nil {
		return "", "", err
	}
	if !strings.Contains(url, "://") && !strings.Contains(url, "@") {
		// A local repository path: absolute, so it does not depend on the
		// directory Git runs in.
		absolute, err := filepath.Abs(url)
		if err != nil {
			return "", "", err
		}
		url = absolute
	}
	dir := filepath.Join(product, filepath.FromSlash(CatalogueCache), unsafeRefPath.ReplaceAllString(ref, "_"))
	if info, err := os.Lstat(dir); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return "", "", fmt.Errorf("%s must be a directory", relSlash(product, dir))
	}
	git := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		// Never prompt for credentials and never read the product's own
		// repository configuration.
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, tail(output.String(), 20))
		}
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", "", err
		}
		if err := git("init", "--quiet"); err != nil {
			return "", "", err
		}
		if err := git("remote", "add", "origin", url); err != nil {
			return "", "", err
		}
	} else if err := git("remote", "set-url", "origin", url); err != nil {
		return "", "", err
	}
	// A promisor remote with a blob filter: Git fetches the files of the
	// sparse checkout on demand and nothing else.
	for _, setting := range [][2]string{{"remote.origin.promisor", "true"}, {"remote.origin.partialclonefilter", "blob:none"}, {"core.sparseCheckout", "true"}, {"core.autocrlf", "false"}} {
		if err := git("config", setting[0], setting[1]); err != nil {
			return "", "", err
		}
	}
	if err := git("fetch", "--quiet", "--depth=1", "--filter=blob:none", "origin", ref); err != nil {
		return "", "", fmt.Errorf("fetch the catalogue of %s at %s: %w", url, ref, err)
	}
	sparse := []string{"sparse-checkout", "set", "--cone", catalogue.ProfilesDirectory}
	if err := git(sparse...); err != nil {
		return "", "", err
	}
	if err := git("checkout", "--quiet", "--force", "--detach", "FETCH_HEAD"); err != nil {
		return "", "", err
	}
	if !hasCatalogue(dir) {
		return "", "", fmt.Errorf("%s at %s holds no %s", url, ref, catalogue.IndexFile)
	}
	commit, err := gitOutput(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	if folders == nil {
		return dir, commit, nil
	}
	index, err := catalogue.ReadIndex(dir)
	if err != nil {
		return "", "", err
	}
	keys, err := folders(index)
	if err != nil {
		return "", "", err
	}
	for _, key := range keys {
		entry, ok := index.Entry(key)
		if !ok {
			return "", "", fmt.Errorf("the catalogue at %s offers no module %q", ref, key)
		}
		if !slices.Contains(sparse, entry.Path) {
			sparse = append(sparse, entry.Path)
		}
	}
	if len(sparse) > 4 {
		if err := git(sparse...); err != nil {
			return "", "", err
		}
	}
	return dir, commit, nil
}

// gitOutput runs a read-only git command in dir and returns its trimmed output.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(output)), nil
}
