// Command schism assembles x86-64 and AArch64 source into native executables.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"schism/asm"
	"schism/examples"
)

var version = "3.0.0" // one for each bourbon

const usage = `Schism %s - a game engine, in the sense that you may build one with it.

usage:
  schism build <file.asm> [-o out] [-t target] [--gui]   assemble an executable
  schism run <file.asm> [args...]                        assemble and run it here
  schism list <file.asm> [-t target]                     show addresses and bytes
  schism new <name> [--arch x64|arm64]                   start a game
  schism new <name> --bourbon                            start from a windowed game
  schism targets                                         list what it can build for
  schism pour <n>                                        consult the Voice
  schism version

Files named *.x64.asm or *.arm64.asm pick their architecture; otherwise the
target defaults to this machine (%s).
`

func hostTarget() asm.Target {
	t := asm.Target{OS: map[string]string{"darwin": "macos", "windows": "windows"}[runtime.GOOS], Arch: "x64"}
	if t.OS == "" {
		t.OS = "linux"
	}
	if runtime.GOARCH == "arm64" {
		t.Arch = "arm64"
	}
	return t
}

func die(code int, f string, a ...any) {
	fmt.Fprintf(os.Stderr, "schism: "+f+"\n", a...)
	os.Exit(code)
}

type opts struct {
	file, out, target, arch string
	gui, bourbon            bool
	rest                    []string
}

func parse(args []string, passRest bool) opts {
	var o opts
	val := func(i *int) string {
		*i++
		if *i >= len(args) {
			die(2, "%s needs a value", args[*i-1])
		}
		return args[*i]
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case o.file != "" && passRest:
			o.rest = append(o.rest, a)
		case a == "-o":
			o.out = val(&i)
		case a == "-t" || a == "--target":
			o.target = val(&i)
		case a == "--arch":
			o.arch = val(&i)
		case a == "--gui":
			o.gui = true
		case a == "--bourbon":
			o.bourbon = true
		case strings.HasPrefix(a, "-") && a != "-":
			die(2, "unknown option %s", a)
		case o.file == "":
			o.file = a
		default:
			die(2, "unexpected argument %q", a)
		}
	}
	return o
}

func pickTarget(o opts) asm.Target {
	if o.target != "" {
		t, err := asm.ParseTarget(o.target)
		if err != nil {
			die(2, "%v", err)
		}
		return t
	}
	t := hostTarget()
	base := strings.ToLower(filepath.Base(o.file))
	for _, a := range []string{"x64", "arm64"} {
		if strings.Contains(base, "."+a+".") {
			t.Arch = a
		}
	}
	return t
}

func assemble(o opts, t asm.Target) *asm.Result {
	if o.file == "" {
		die(2, "which file?")
	}
	src, err := os.ReadFile(o.file)
	if err != nil {
		die(1, "%v", err)
	}
	r, err := asm.Assemble(o.file, string(src), asm.Options{Target: t, Read: os.ReadFile, Name: stem(o.file), GUI: o.gui})
	if err != nil {
		var es asm.Errors
		if errors.As(err, &es) {
			for _, e := range es {
				fmt.Fprintln(os.Stderr, e)
			}
			if len(es) == 1 {
				die(1, "1 heresy. Nothing was written.")
			}
			die(1, "%d heresies. Nothing was written.", len(es))
		}
		die(1, "%v", err)
	}
	return r
}

func stem(f string) string {
	b := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
	b = strings.TrimSuffix(strings.TrimSuffix(b, ".x64"), ".arm64")
	return b
}

// write replaces the file instead of rewriting it: macOS remembers the
// signature of an inode and kills a program changed in place.
func write(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".schism-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o755)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

func main() {
	if len(os.Args) < 2 {
		fmt.Printf(usage, version, hostTarget())
		return
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "build":
		o := parse(args, false)
		t := pickTarget(o)
		r := assemble(o, t)
		if o.out == "" {
			o.out = filepath.Join(filepath.Dir(o.file), stem(o.file))
			switch t.OS {
			case "windows":
				o.out += ".exe"
			case "bin":
				o.out += ".bin"
			}
		}
		if a, err := filepath.Abs(o.out); err == nil {
			if b, err := filepath.Abs(o.file); err == nil && a == b {
				die(2, "refusing to overwrite the source file; choose a name with -o")
			}
		}
		if err := write(o.out, r.Binary); err != nil {
			die(1, "%v", err)
		}
		fmt.Printf("%s: %d bytes for %s (%d of code)\n", o.out, len(r.Binary), t, r.Sizes[".text"])
	case "run":
		o := parse(args, true)
		t := pickTarget(o)
		if t.OS != hostTarget().OS {
			die(2, "cannot run a %s program on %s", t, hostTarget())
		}
		r := assemble(o, t)
		dir, err := os.MkdirTemp("", "schism")
		if err != nil {
			die(1, "%v", err)
		}
		p := filepath.Join(dir, stem(o.file))
		if t.OS == "windows" {
			p += ".exe"
		}
		if err := write(p, r.Binary); err != nil {
			die(1, "%v", err)
		}
		c := exec.Command(p, o.rest...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = c.Run()
		// Windows may hold on to a program for a moment after it ends
		for i := 0; os.RemoveAll(dir) != nil && i < 20; i++ {
			time.Sleep(50 * time.Millisecond)
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if ee.ExitCode() < 0 {
				die(1, "the program died: %v", ee)
			}
			os.Exit(ee.ExitCode())
		}
		if err != nil {
			die(1, "%v", err)
		}
	case "list":
		o := parse(args, false)
		r := assemble(o, pickTarget(o))
		for _, l := range r.Listing {
			b := l.Bytes
			for first := true; first || len(b) > 0; first = false {
				n := min(len(b), 8)
				if first {
					fmt.Printf("%4d  %-9x %-24x %s\n", l.Line, l.Addr, b[:n], l.Text)
				} else {
					fmt.Printf("      %-9s %x\n", "", b[:n])
				}
				b = b[n:]
			}
		}
	case "new":
		o := parse(args, false)
		if o.file == "" {
			die(2, "name your game: schism new <name>")
		}
		arch := o.arch
		if arch == "" {
			arch = hostTarget().Arch
		}
		fs, from := examples.FS, "peak."
		if o.bourbon {
			fs, from = examples.Bourbon, "bourbon."
		}
		from += arch + ".asm"
		src, err := fs.ReadFile(from)
		if err != nil {
			die(2, "the arch is x64 or arm64")
		}
		if err := os.Mkdir(o.file, 0o755); err != nil {
			die(1, "%v", err)
		}
		name := "game." + arch + ".asm"
		p := filepath.Join(o.file, name)
		if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(src), from, name)), 0o644); err != nil {
			die(1, "%v", err)
		}
		if o.bourbon { // the parts both architectures share
			for _, f := range []string{"bourbon.art.asm", "bourbon.mac.asm", "bourbon.win.asm", "arbiter.raw", "crypt.raw"} {
				b, err := fs.ReadFile(f)
				if err == nil {
					err = os.WriteFile(filepath.Join(o.file, f), b, 0o644)
				}
				if err != nil {
					die(1, "%v", err)
				}
			}
			if hostTarget().OS == "linux" {
				fmt.Printf("created %s\n\nThis one opens a window on macOS and Windows only. Build it with -t macos-%s\nor -t windows-%s and carry it there.\n", p, arch, arch)
				return
			}
		}
		fmt.Printf("created %s\n\n  schism run %s\n\nIt already works. Whatever happens next is your doing.\n", p, p)
	case "targets":
		for _, t := range asm.Targets {
			mark := ""
			if t == hostTarget() {
				mark = "  (this machine)"
			}
			fmt.Printf("%s%s\n", t, mark)
		}
	case "pour":
		n := -1
		if len(args) == 1 {
			if v, err := strconv.Atoi(args[0]); err == nil {
				n = v
			}
		}
		switch {
		case n < 0:
			die(2, "pour how many? (0, 1, 2, 3, ...)")
		case n < 3:
			fmt.Println("You hear nothing. The manual remains a manual.")
		case n == 3:
			fmt.Println("You hear a voice. It says: \"mov is a suggestion. lea is the truth.\"")
		default:
			fmt.Println("You have passed the Peak. Step away from the linker. Drink some water.")
		}
	case "version", "--version", "-v":
		fmt.Printf("schism %s (%s)\n", version, hostTarget())
	case "help", "--help", "-h":
		fmt.Printf(usage, version, hostTarget())
	default:
		die(2, "unknown command %q; try `schism help`", os.Args[1])
	}
}
