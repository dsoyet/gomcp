package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"
)

// The only thread is still suspended, so no descendant can escape the job.
func attachProcess(job windows.Handle, pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err = windows.AssignProcessToJobObject(job, h); err != nil {
		return err
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)
	var e windows.ThreadEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Thread32First(snapshot, &e); err == nil; err = windows.Thread32Next(snapshot, &e) {
		if e.OwnerProcessID == pid {
			thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, e.ThreadID)
			if err != nil {
				return err
			}
			defer windows.CloseHandle(thread)
			_, err = windows.ResumeThread(thread)
			return err
		}
	}
	return err
}

var secret = regexp.MustCompile(`(?i)sk-[a-z0-9_-]+|(?:authorization|bearer|api[_ -]?key|password|token|secret)["' :=]+.*|://[^/\s]+@`)

func logErrors(r io.Reader, key string, report func(string)) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := secret.ReplaceAllString(strings.ReplaceAll(scanner.Text(), key, "[redacted]"), "[redacted]")
		if len(line) > 2048 {
			line = line[:2048] + "..."
		}
		if line != "" {
			report("MCP: " + line)
		}
	}
	if scanner.Err() != nil {
		io.Copy(io.Discard, r)
	}
}

type external struct {
	mcp.IOTransport
	done     chan struct{}
	failure  chan struct{}
	closeJob func()
}

func (s *external) stop() {
	s.closeJob()
	<-s.done
}

func startExternal(p profile, report func(string)) (*external, error) {
	args, err := windows.DecomposeCommandLine(strings.TrimSpace(p.command()))
	if err != nil || len(args) == 0 || args[0] == "" {
		return nil, errors.New("invalid command")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW, HideWindow: true}
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(v, "=")
		if !strings.Contains(v, p.Control.Key) && !strings.Contains(strings.ToUpper(name), "API_KEY") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	started := false
	defer func() {
		if !started {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	stderr, w, err := os.Pipe()
	if err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	cmd.Stderr = w
	defer w.Close()
	if err = cmd.Start(); err != nil {
		stderr.Close()
		return nil, err
	}
	if err = attachProcess(job, uint32(cmd.Process.Pid)); err != nil {
		stderr.Close()
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	started = true
	s := &external{IOTransport: mcp.IOTransport{Reader: out, Writer: in}, done: make(chan struct{}), failure: make(chan struct{}, 1), closeJob: sync.OnceFunc(func() { windows.CloseHandle(job) })}
	logs := make(chan struct{})
	go func() { defer close(logs); logErrors(stderr, p.Control.Key, report) }()
	go func() {
		defer close(s.done)
		cmd.Wait()
		s.fail()
		s.closeJob()
		<-logs
		stderr.Close()
		in.Close()
		out.Close()
	}()
	return s, nil
}

func (s *external) fail() {
	select {
	case s.failure <- struct{}{}:
	default:
	}
}

type checkedConn struct {
	mcp.Connection
	server *external
}

func (s *external) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := s.IOTransport.Connect(ctx)
	if err != nil {
		s.fail()
		return nil, err
	}
	return &checkedConn{c, s}, nil
}
func (c *checkedConn) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.Connection.Read(ctx)
	if err != nil && ctx.Err() == nil {
		c.server.fail()
	}
	return msg, err
}
func (c *checkedConn) Write(ctx context.Context, msg jsonrpc.Message) error {
	err := c.Connection.Write(ctx, msg)
	if err != nil && ctx.Err() == nil {
		c.server.fail()
	}
	return err
}
