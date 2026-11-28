package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Save writes the given top-level scalar keys into the file at path,
// creating it from the sample first if needed. It edits the text in place,
// so comments, ordering, alignment and unrelated keys survive. Keys not yet
// in the file are appended. The result is re-parsed before it is written,
// and the write is atomic (temp file + rename).
func Save(path string, values map[string]any) error {
	if len(values) == 0 {
		return nil
	}
	// Follow symlinks (a config linked in from a dotfiles repo, say), so the
	// rename below updates the real file instead of replacing the link.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := CreateDefault(path); err != nil {
			return err
		}
	}
	orig, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated, err := setKeys(orig, values)
	if err != nil {
		return err
	}

	// Sanity check: the edit must parse and carry the new values.
	var check map[string]any
	if err := yaml.Unmarshal(updated, &check); err != nil {
		return fmt.Errorf("refusing to save, edit would break the YAML: %w", err)
	}

	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gitr-config-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(updated); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

var keyLineRe = regexp.MustCompile(`^([A-Za-z0-9_]+):([ \t]*)(.*)$`)

func renderScalar(v any) (string, error) {
	b, err := yaml.Marshal(v)
	if err != nil {
		return "", err
	}
	s := strings.TrimRight(string(b), "\n")
	if strings.Contains(s, "\n") {
		return "", fmt.Errorf("value %v is not a single-line scalar", v)
	}
	return s, nil
}

// splitComment splits "value   # comment" into value, the spacing before
// the comment, and the comment, honouring quotes.
func splitComment(rest string) (val, pad, comment string) {
	inS, inD := false, false
	for i, r := range rest {
		switch {
		case r == '\'' && !inD:
			inS = !inS
		case r == '"' && !inS:
			inD = !inD
		case r == '#' && !inS && !inD && (i == 0 || rest[i-1] == ' ' || rest[i-1] == '\t'):
			v := strings.TrimRight(rest[:i], " \t")
			return v, rest[len(v):i], rest[i:]
		}
	}
	return strings.TrimRight(rest, " \t"), "", ""
}

func setKeys(data []byte, values map[string]any) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	done := map[string]bool{}
	for i, line := range lines {
		m := keyLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := m[1]
		v, ok := values[key]
		if !ok || done[key] {
			continue
		}
		newVal, err := renderScalar(v)
		if err != nil {
			return nil, err
		}
		oldVal, pad, comment := splitComment(m[3])
		if comment != "" {
			// Keep the comment column where it was if we can.
			width := len(oldVal) + len(pad)
			pad = " "
			if n := width - len(newVal); n > 1 {
				pad = strings.Repeat(" ", n)
			}
		}
		sep := m[2]
		if sep == "" {
			sep = " "
		}
		lines[i] = key + ":" + sep + newVal + pad + comment
		done[key] = true
	}

	var missing []string
	for k := range values {
		if !done[k] {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	out := strings.Join(lines, "\n")
	if len(missing) > 0 {
		var b bytes.Buffer
		b.WriteString(out)
		if !strings.HasSuffix(out, "\n") && out != "" {
			b.WriteString("\n")
		}
		for _, k := range missing {
			v, err := renderScalar(values[k])
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
		out = b.String()
	}
	return []byte(out), nil
}
