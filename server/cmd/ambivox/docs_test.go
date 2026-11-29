package main

import (
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

type documentedOption struct{ flag, env string }

var (
	quoted   = regexp.MustCompile("`([^`]+)`")
	variable = regexp.MustCompile(`AMBIVOX_[A-Z_]+`)
)

func documentedOptions(t *testing.T) []documentedOption {
	t.Helper()
	docs, err := os.ReadFile("../../../docs/OPERATIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	section := string(docs)
	section = section[strings.Index(section, "### ambivox (server)"):]
	section = section[:strings.Index(section, "### ambivox-media")]

	var options []documentedOption
	for line := range strings.SplitSeq(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 4 || !strings.Contains(cells[2], "AMBIVOX_") && !strings.Contains(cells[1], "`-") {
			continue
		}
		var flags []string
		for _, match := range quoted.FindAllStringSubmatch(cells[1], -1) {
			flags = append(flags, strings.TrimPrefix(match[1], "-"))
		}
		envs := variable.FindAllString(cells[2], -1)
		switch {
		case len(flags) == 0 && len(envs) == 1:
			options = append(options, documentedOption{"", envs[0]})
		case len(envs) == 0:
			for _, name := range flags {
				options = append(options, documentedOption{name, ""})
			}
		case len(flags) == len(envs):
			for i := range flags {
				options = append(options, documentedOption{flags[i], envs[i]})
			}
		default:
			t.Fatalf("OPERATIONS.md: cannot pair flags and variables in %q", line)
		}
	}
	return options
}

func sample(f *flag.Flag) string {
	switch value := f.Value.(flag.Getter).Get().(type) {
	case bool:
		if value {
			return "0"
		}
		return "1"
	case int, uint:
		return "7"
	case time.Duration:
		return "2h"
	default:
		return "documented"
	}
}

func TestOptionsMatchTheDocs(t *testing.T) {
	var o options
	base, err := newFlagSet(&o)
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for _, option := range documentedOptions(t) {
		if option.flag == "" {
			t.Setenv(option.env, "documented")
			var withEnv options
			if _, err := newFlagSet(&withEnv); err != nil || withEnv.accessKey != "documented" {
				t.Errorf("%s does not set the access key", option.env)
			}
			continue
		}
		documented[option.flag] = true
		f := base.Lookup(option.flag)
		if f == nil {
			t.Errorf("OPERATIONS.md documents -%s, which does not exist", option.flag)
			continue
		}
		if option.env == "" {
			continue
		}
		t.Setenv(option.env, sample(f))
		var withEnv options
		fs, err := newFlagSet(&withEnv)
		if err != nil {
			t.Fatal(err)
		}
		if fs.Lookup(option.flag).DefValue == f.DefValue {
			t.Errorf("%s does not change the default of -%s", option.env, option.flag)
		}
	}
	base.VisitAll(func(f *flag.Flag) {
		if !documented[f.Name] {
			t.Errorf("-%s is missing from OPERATIONS.md", f.Name)
		}
	})
}

func TestTheInstallerInstallsThisRelease(t *testing.T) {
	script, err := os.ReadFile("../../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	release := version[:strings.LastIndex(version, ".")]
	if !strings.Contains(string(script), "\nVERSION=\""+release+"\"\n") {
		t.Errorf("scripts/install.sh does not install %s", release)
	}
}
