package localexec

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/kaloriequeen/clibuild/errtype"
	"github.com/kaloriequeen/lookout/localdata"
	"github.com/kaloriequeen/lookout/sanitize"
)

// ExecReadOutput runs a command and captures its stdout and stderr, returning
// them as strings along with any error. Pass a non-nil stdin to pipe input to
// the command; pass nil for no stdin. On Windows paths (C:\...) running under
// WSL, the path is transparently converted via wslpath before execution.
func ExecReadOutput(stdin io.Reader, command_string string, args ...string) (string, string, error) {
	if runtime.GOOS == "linux" && isWinPath(command_string) {
		translated_cmd, err := wslPathConvert(command_string)
		if err != nil {
			return "", "", err
		}
		command_string = translated_cmd
	}
	shell_command := exec.Command(command_string, args...)
	shell_command.Env = os.Environ()
	shell_command.Stdin = stdin
	var stdout, stderr bytes.Buffer
	shell_command.Stdout = &stdout
	shell_command.Stderr = &stderr
	err := shell_command.Run()
	output := stdout.String()
	logs := stderr.String()
	if err != nil {
		return output, logs, &errtype.ShellError{
			Message: fmt.Sprintf("Command '%s' failed:\n%s\nstderr:\n%s", shell_command, err, logs),
			Origin:  err,
		}
	}
	return output, logs, nil
}

// ExecScriptReadOutput writes script to a temporary file, then runs it with
// the given executable and args, capturing stdout and stderr. The temporary
// file is removed after the command completes.
func ExecScriptReadOutput(executable string, script string, args []string) (string, string, error) {
	f, err := os.CreateTemp("", "lookout_script")
	if err != nil {
		return "", "", fmt.Errorf("could not create tmp file")
	}
	filename := f.Name()
	defer os.Remove(filename) // clean up
	localdata.OverwriteFile(filename, []byte(script))
	final_args := append([]string{filename}, args...)
	return ExecReadOutput(nil, executable, final_args...)
}

// BuildAndRunCommand runs a command and captures its output, choosing how to
// invoke it based on which of file or script is provided. If file is non-empty
// it is prepended to args and passed directly to the executable. If script is
// non-empty it is written to a temp file and run via ExecScriptReadOutput.
// If neither is provided the executable is run with args alone.
func BuildAndRunCommand(executable string, file string, script string, args []string) (string, string, error) {
	var output, logs string
	var err error
	if len(file) > 0 {
		final_args := append([]string{file}, args...)
		output, logs, err = ExecReadOutput(nil, executable, final_args...)
	} else if len(script) > 0 {
		output, logs, err = ExecScriptReadOutput(executable, script, args)
	} else {
		output, logs, err = ExecReadOutput(nil, executable, args...)
	}
	if err != nil {
		return output, logs, err
	}

	return output, logs, nil
}

// ExecAsShell runs a command with its stdout and stderr both wired to the
// process's stderr, so any output surfaces in the CLI without being captured.
// Pass a non-nil stdin to pipe input to the command; pass nil to inherit
// os.Stdin, which preserves interactive behavior (e.g. opening an editor).
func ExecAsShell(stdin io.Reader, command_string string, args ...string) error {
	if runtime.GOOS == "linux" && isWinPath(command_string) {
		translated_cmd, err := wslPathConvert(command_string)
		if err != nil {
			return err
		}
		command_string = translated_cmd
	}
	shell_command := exec.Command(command_string, args...)
	shell_command.Env = os.Environ()
	shell_command.Stdout = os.Stderr
	shell_command.Stderr = os.Stderr
	if stdin != nil {
		shell_command.Stdin = stdin
	} else {
		shell_command.Stdin = os.Stdin
	}
	err := shell_command.Run()
	if err != nil {
		return &errtype.ShellError{
			Message: fmt.Sprintf("command '%s' failed:\n%s", shell_command, err),
			Origin:  err,
		}
	}
	return nil
}

// ExecDetached starts a command in the background and returns the running
// *exec.Cmd without waiting for it to finish. The caller is responsible for
// tracking the process (e.g. recording its PID) and cleaning it up later.
func ExecDetached(command_string string, args ...string) (*exec.Cmd, error) {
	if runtime.GOOS == "linux" && isWinPath(command_string) {
		translated_cmd, err := wslPathConvert(command_string)
		if err != nil {
			return nil, err
		}
		command_string = translated_cmd
	}
	shell_command := exec.Command(command_string, args...)
	shell_command.Env = os.Environ()
	err := shell_command.Start()
	if err != nil {
		return nil, &errtype.ShellError{
			Message: fmt.Sprintf("Command '%s' failed to start:\n%s", shell_command, err),
			Origin:  err,
		}
	}
	return shell_command, nil
}

func wslPathConvert(command_string string) (string, error) {
	if runtime.GOOS == "linux" && isWinPath(command_string) {
		wsl_path, err_log, err := ExecReadOutput(nil, "wslpath", "-u", command_string)
		if err != nil {
			return "", fmt.Errorf("detected use of windows path on linux, failed attempt to use wslpath: %s\ntrace: %s", err, err_log)
		}
		command_string = sanitize.ReplaceAllNewlines(wsl_path)
	}
	return command_string, nil
}

func isWinPath(command_string string) bool {
	return strings.HasPrefix(command_string, "C:\\") || strings.HasPrefix(command_string, "C:/")
}
