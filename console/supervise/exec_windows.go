package supervise

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 10's PROC_THREAD_ATTRIBUTE_JOB_LIST. The pinned x/sys version
// exposes the attribute-list API but does not name this attribute.
const procThreadAttributeJobList = 0x0002000d

func startProcess(cmd *exec.Cmd) (*processTree, error) {
	return startWindowsProcess(cmd, nil, nil)
}

// Supervisor supplies a plain exec.Cmd, with no input or custom process
// attributes. Keep that contract explicit instead of partially honoring
// unsupported exec.Cmd configurations. The per-call test hooks observe owned
// handles before creation and the child immediately after kernel creation,
// before any Go process bookkeeping. Production callers supply nil hooks.
func startWindowsProcess(cmd *exec.Cmd, created func(uint32), prepared func(*processTree, []windows.Handle) error) (_ *processTree, result error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	if cmd.Path == "" {
		return nil, errors.New("exec: no command")
	}
	if cmd.Process != nil {
		return nil, errors.New("exec: already started")
	}
	if cmd.Stdin != nil || cmd.SysProcAttr != nil || cmd.Cancel != nil || len(cmd.ExtraFiles) != 0 {
		return nil, errors.New("Windows supervisor requires a plain command without stdin, custom process attributes, cancellation, or extra files")
	}
	application, commandLine, directory, environment, err := windowsCommand(cmd)
	if err != nil {
		return nil, err
	}
	output, files, err := prepareProcessOutput(cmd)
	if err != nil {
		return nil, err
	}
	var handles []windows.Handle
	var info windows.ProcessInformation
	tree := &processTree{cmd: cmd, output: output}
	defer func() {
		// Parent copies of inherited handles must close on every path; a
		// surviving copy would prevent EOF even after the child exits.
		for _, handle := range handles {
			result = errors.Join(result, windows.CloseHandle(handle))
		}
		result = errors.Join(result, output.closeChildFiles())
		if result != nil {
			result = errors.Join(result, tree.kill(), tree.close())
			if info.Process != 0 {
				state, err := windows.WaitForSingleObject(info.Process, 30000)
				if err != nil || state != windows.WAIT_OBJECT_0 {
					result = errors.Join(result, fmt.Errorf("reap failed Windows child: state=%d error=%v", state, err))
				}
			}
			if cmd.Process != nil {
				result = errors.Join(result, cmd.Process.Release())
			}
			output.closeReaders()
		}
		if info.Thread != 0 {
			_ = windows.CloseHandle(info.Thread)
		}
		if info.Process != 0 {
			_ = windows.CloseHandle(info.Process)
		}
	}()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create Windows process job: %w", err)
	}
	tree.job = job
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, fmt.Errorf("configure Windows process job: %w", err)
	}
	attributes, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, fmt.Errorf("create Windows startup attributes: %w", err)
	}
	defer attributes.Delete()
	if err := attributes.Update(procThreadAttributeJobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); err != nil {
		return nil, fmt.Errorf("assign Windows job during process creation (requires Windows 10 or later): %w", err)
	}
	for _, file := range files {
		var handle windows.Handle
		if err := windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(file.Fd()), windows.CurrentProcess(), &handle, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return nil, fmt.Errorf("prepare Windows child stream: %w", err)
		}
		handles = append(handles, handle)
	}
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
		return nil, fmt.Errorf("restrict inherited Windows handles: %w", err)
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput, startup.StdOutput, startup.StdErr = handles[0], handles[1], handles[2]
	flags := uint32(windows.CREATE_SUSPENDED | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT)
	if prepared != nil {
		if err := prepared(tree, handles); err != nil {
			return nil, err
		}
	}
	// Job assignment is part of CreateProcess. A parent death immediately
	// after this call closes the job and terminates even a suspended child.
	// https://devblogs.microsoft.com/oldnewthing/20230209-00/?p=107812
	if err := windows.CreateProcess(application, commandLine, nil, nil, true, flags, &environment[0], directory, &startup.StartupInfo, &info); err != nil {
		return nil, &os.PathError{Op: "create process", Path: cmd.Path, Err: err}
	}
	if created != nil {
		created(info.ProcessId)
	}
	// Retain the native handle until FindProcess has acquired its own; the
	// process ID cannot be recycled in between, even if startup fails.
	cmd.Process, err = os.FindProcess(int(info.ProcessId))
	if err != nil {
		return nil, fmt.Errorf("retain Windows child process: %w", err)
	}
	if previous, err := windows.ResumeThread(info.Thread); err != nil || previous != 1 {
		return nil, fmt.Errorf("resume owned Windows child: suspend count=%d error=%v", previous, err)
	}
	output.startCopies()
	return tree, nil
}

func windowsCommand(cmd *exec.Cmd) (application, commandLine, directory *uint16, environment []uint16, result error) {
	path := cmd.Path
	if cmd.Dir != "" && !filepath.IsAbs(path) {
		dir, err := filepath.Abs(cmd.Dir)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		volume := filepath.VolumeName(path)
		switch {
		case volume != "":
			if strings.EqualFold(volume, filepath.VolumeName(dir)) {
				path = filepath.Join(dir, strings.TrimPrefix(path, volume))
			}
		case os.IsPathSeparator(path[0]):
			path = filepath.VolumeName(dir) + path
		default:
			path = filepath.Join(dir, path)
		}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	// Match exec.Cmd's extension handling: an explicit PATHEXT extension
	// names that exact executable, even when it is missing. LookPath would
	// otherwise substitute e.g. missing.exe.exe for missing.exe.
	if !hasExecutableExtension(path) {
		path, err = exec.LookPath(path)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	application, err = windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	args := cmd.Args
	if len(args) == 0 {
		args = []string{cmd.Path}
	}
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = windows.EscapeArg(arg)
	}
	commandLine, err = windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if cmd.Dir != "" {
		directory, err = windows.UTF16PtrFromString(cmd.Dir)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	// Environ provides exec.Cmd's Windows case-insensitive de-duplication
	// and required SystemRoot value, but intentionally drops NUL errors.
	for _, value := range cmd.Env {
		if strings.ContainsRune(value, 0) {
			return nil, nil, nil, nil, errors.New("exec: environment variable contains NUL")
		}
	}
	env := cmd.Environ()
	slices.SortFunc(env, func(a, b string) int { return strings.Compare(environmentKey(a), environmentKey(b)) })
	for _, value := range env {
		environment = append(environment, utf16.Encode([]rune(value))...)
		environment = append(environment, 0)
	}
	if len(environment) == 0 {
		environment = append(environment, 0)
	}
	environment = append(environment, 0)
	return application, commandLine, directory, environment, nil
}

func hasExecutableExtension(path string) bool {
	extension := filepath.Ext(path)
	if extension == "" {
		return false
	}
	extensions := os.Getenv("PATHEXT")
	if extensions == "" {
		extensions = ".COM;.EXE;.BAT;.CMD"
	}
	for _, candidate := range strings.Split(extensions, ";") {
		if candidate == "" {
			continue
		}
		if candidate[0] != '.' {
			candidate = "." + candidate
		}
		if strings.EqualFold(extension, candidate) {
			return true
		}
	}
	return false
}

func environmentKey(value string) string {
	index := strings.IndexByte(value, '=')
	if index == 0 {
		index = strings.IndexByte(value[1:], '=') + 1 // Windows' =C:= drive entries.
	}
	if index > 0 {
		value = value[:index]
	}
	return strings.ToUpper(value)
}

type processOutput struct {
	childFiles []*os.File
	readers    []*os.File
	copies     []func() error
	results    chan error
}

func prepareProcessOutput(cmd *exec.Cmd) (_ *processOutput, _ [3]*os.File, result error) {
	output := &processOutput{}
	defer func() {
		if result != nil {
			result = errors.Join(result, output.closeChildFiles())
			output.closeReaders()
		}
	}()
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, [3]*os.File{}, err
	}
	output.childFiles = append(output.childFiles, null)
	stdout, err := output.writerFile(cmd.Stdout, null)
	if err != nil {
		return nil, [3]*os.File{}, err
	}
	stderr := stdout
	if cmd.Stdout == nil || reflect.TypeOf(cmd.Stdout) != reflect.TypeOf(cmd.Stderr) || !reflect.TypeOf(cmd.Stdout).Comparable() || cmd.Stdout != cmd.Stderr {
		stderr, err = output.writerFile(cmd.Stderr, null)
		if err != nil {
			return nil, [3]*os.File{}, err
		}
	}
	return output, [3]*os.File{null, stdout, stderr}, nil
}

func (output *processOutput) writerFile(writer io.Writer, null *os.File) (*os.File, error) {
	if writer == nil {
		return null, nil
	}
	if file, ok := writer.(*os.File); ok {
		return file, nil
	}
	reader, child, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	output.childFiles = append(output.childFiles, child)
	output.readers = append(output.readers, reader)
	output.copies = append(output.copies, func() error {
		_, err := io.Copy(writer, reader)
		_ = reader.Close()
		return err
	})
	return child, nil
}

func (output *processOutput) startCopies() {
	output.results = make(chan error, len(output.copies))
	for _, copyOutput := range output.copies {
		go func() { output.results <- copyOutput() }()
	}
}

func (output *processOutput) closeChildFiles() error {
	var result error
	for _, file := range output.childFiles {
		result = errors.Join(result, file.Close())
	}
	output.childFiles = nil
	return result
}

func (output *processOutput) closeReaders() {
	for _, reader := range output.readers {
		_ = reader.Close()
	}
}

func (tree *processTree) wait() error {
	state, result := tree.cmd.Process.Wait()
	tree.cmd.ProcessState = state
	if result == nil && !state.Success() {
		result = &exec.ExitError{ProcessState: state}
	}
	defer tree.output.closeReaders()
	var deadline <-chan time.Time
	if tree.cmd.WaitDelay > 0 {
		timer := time.NewTimer(tree.cmd.WaitDelay)
		defer timer.Stop()
		deadline = timer.C
	}
	for remaining := len(tree.output.copies); remaining > 0; remaining-- {
		select {
		case err := <-tree.output.results:
			if result == nil {
				result = err
			}
		case <-deadline:
			tree.output.closeReaders()
			if result == nil {
				result = exec.ErrWaitDelay
			}
			deadline = nil
			remaining++ // Still collect this copy's result after closing its pipe.
		}
	}
	return result
}
