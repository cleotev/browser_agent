//go:build lbatest

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/cleotev/browser_agent/internal/proto"
)

// kv is one key of an object that keeps its key order.
type kv struct {
	key string
	val any
}

// object is a JSON object in the field order of a table struct.
type object []kv

var (
	durationType = reflect.TypeOf(Duration(0))
	rawType      = reflect.TypeOf(json.RawMessage(nil))
)

// structTree turns one table struct into an object, with the values in the place of
// the references. The keys are the json names, in the field order of the struct. A
// field with its zero value is left out, as are the keys in skip. Only a field with
// the tag ref is expanded.
func structTree(v reflect.Value, sc *scope, skip ...string) (object, error) {
	var out object
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if !sf.IsExported() || name == "" || name == "-" || slices.Contains(skip, name) || v.Field(i).IsZero() {
			continue
		}
		val, err := valueTree(v.Field(i), sf.Tag.Get("ref") != "", sc)
		if err != nil {
			return nil, err
		}
		out = append(out, kv{name, val})
	}
	return out, nil
}

// valueTree turns one field into a value of the tree. A text field stays a text: a
// lone reference keeps its type only inside a raw JSON field.
func valueTree(v reflect.Value, ref bool, sc *scope) (any, error) {
	switch v.Type() {
	case durationType:
		return Duration(v.Int()).String(), nil
	case rawType:
		if ref {
			return expandJSON(v.Bytes(), sc)
		}
		var x any
		err := json.Unmarshal(v.Bytes(), &x)
		return x, err
	}
	switch v.Kind() {
	case reflect.String:
		if ref {
			return expandText(v.String(), sc)
		}
		return v.String(), nil
	case reflect.Bool:
		return v.Bool(), nil
	case reflect.Int, reflect.Int64:
		return v.Int(), nil
	case reflect.Pointer:
		return valueTree(v.Elem(), ref, sc)
	case reflect.Struct:
		return structTree(v, sc)
	case reflect.Slice:
		list := make([]any, v.Len())
		for i := range list {
			x, err := valueTree(v.Index(i), ref, sc)
			if err != nil {
				return nil, err
			}
			list[i] = x
		}
		return list, nil
	case reflect.Map:
		m := make(map[string]any, v.Len())
		for it := v.MapRange(); it.Next(); {
			x, err := valueTree(it.Value(), ref, sc)
			if err != nil {
				return nil, err
			}
			m[it.Key().String()] = x
		}
		return m, nil
	}
	return nil, fmt.Errorf("gaterun: no tree form for the type %s", v.Type())
}

// encodeTree appends the JSON text of a tree. json.Marshal cannot do it: an object
// keeps its key order, and a placeholder prints as <name> with no quotes. A map
// prints in key order, and no character of a text is escaped for HTML.
func encodeTree(buf []byte, v any) []byte {
	switch v := v.(type) {
	case placeholder:
		return append(buf, v.String()...)
	case object:
		buf = append(buf, '{')
		for i, f := range v {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = encodeTree(buf, f.key)
			buf = append(buf, ':')
			buf = encodeTree(buf, f.val)
		}
		return append(buf, '}')
	case map[string]any:
		buf = append(buf, '{')
		for i, k := range slices.Sorted(maps.Keys(v)) {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = encodeTree(buf, k)
			buf = append(buf, ':')
			buf = encodeTree(buf, v[k])
		}
		return append(buf, '}')
	case []any:
		buf = append(buf, '[')
		for i, x := range v {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf = encodeTree(buf, x)
		}
		return append(buf, ']')
	case []string:
		list := make([]any, len(v))
		for i, s := range v {
			list[i] = s
		}
		return encodeTree(buf, list)
	case int64:
		return strconv.AppendInt(buf, v, 10)
	}
	data, err := proto.EncodeValue(v)
	if err != nil {
		return append(buf, "null"...)
	}
	return append(buf, data...)
}

// seedHosts are the three loopback hosts that the seed answers for, in order.
var seedHosts = []string{"127.0.0.1", "localhost", "[::1]"}

// seedPage is the page that the seed opens on each loopback host.
const seedPage = "/m2/empty.html"

// seedTarget is one site of the seed. The label stands in the SEED line.
type seedTarget struct {
	label string // "<host>:<port>", or the host of a site URL.
	url   string
}

// seedTargets returns the three loopback hosts on the port, and then each site.
func seedTargets(port int, sites []string) []seedTarget {
	var targets []seedTarget
	for _, host := range seedHosts {
		label := host + ":" + strconv.Itoa(port)
		targets = append(targets, seedTarget{label, "http://" + label + seedPage})
	}
	for _, site := range sites {
		label := site
		if u, err := url.Parse(site); err == nil && u.Host != "" {
			label = u.Host
		}
		targets = append(targets, seedTarget{label, site})
	}
	return targets
}

// printSeedDry prints the SEED lines that the verb seed would write.
func printSeedDry(o seedOptions, w io.Writer) {
	for _, t := range seedTargets(o.port, o.sites) {
		fmt.Fprintf(w, "SEED %s dry run\n", t.label)
	}
}

// printDry prints the rows of one run in run order, with one STEP line for each step,
// one CLEANUP line for each cleanup step, and with the references in place. rows are
// those of Table.pick. It starts nothing and writes no file. The table passed the
// validator before.
func printDry(t *Table, rows []*Row, o runOptions, w io.Writer) error {
	only := ""
	if len(o.only) > 0 {
		only = " (--only " + strings.Join(o.only, ",") + ")"
	}
	fmt.Fprintf(w, "TABLE %s: %d files, %d rows, %d rows of step %s%s\n", t.Folder, len(t.Files), len(t.Rows), len(rows), o.step, only)
	if anyChrome(rows) {
		// The port of the server is not known in a dry run.
		for _, host := range seedHosts {
			fmt.Fprintf(w, "SEED %s:<port> dry run\n", host)
		}
	}
	for _, r := range rows {
		if err := printDryRow(r, w); err != nil {
			return fmt.Errorf("%s: %s: %w", r.file, r.label(), err)
		}
	}
	return nil
}

// homeActs names the acts on the Chrome of the home of a row with profile_seed false,
// in order: no start before the row, and then those of the first start of the row
// (rowRun.chromeStart). Each other home has the first run of firstRuns. A bare row
// (ChromeSpec.bare) has a first start with no pairing and no seed.
func homeActs(r *Row) string {
	c := r.Chrome
	acts := []string{"setup --no-seed"}
	if !c.Registered {
		acts = append(acts, "no register")
	}
	if c.Ext == extNext {
		acts = append(acts, "ext-next")
	}
	start := "start, pair"
	switch {
	case !c.Registered || c.Ext == extNext:
		start = "start"
	case !c.Link:
		start = "start (no link, no pairing)"
	case usesServer(r):
		start = "start, pair, seed"
	}
	return strings.Join(acts, ", ") + ", then the row: " + start
}

func printDryRow(r *Row, w io.Writer) error {
	sc := dryScope()
	fmt.Fprintf(w, "ROW %s [%s] %s: %s\n", r.ID, r.Step, strings.Join(r.UC, ","), r.Title)
	if r.Chrome.Off {
		fmt.Fprintln(w, "CHROME none")
	} else {
		c := r.Chrome
		chrome := object{
			{"profile", c.Profile}, {"panel", c.Panel}, {"tap", c.Tap},
			{"own_home", c.OwnHome}, {"profile_seed", c.seeded()},
		}
		// A key of #481 prints only with a value that is not its default, so the line of
		// each row of an earlier table stays as it was.
		if !c.Registered {
			chrome = append(chrome, kv{"registered", false})
		}
		if !c.Link {
			chrome = append(chrome, kv{"link", false})
		}
		if c.Ext != extPlain {
			chrome = append(chrome, kv{"ext", c.Ext})
		}
		fmt.Fprintf(w, "CHROME %s\n", encodeTree(nil, chrome))
		// The line prints only for a row with the field, so the lines of each other row
		// stay as they were (#493).
		if r.Sandbox != "" {
			fmt.Fprintf(w, "SANDBOX %s: each client and the host under %s -f %s\n", r.Sandbox, sandboxExec, sandboxProfile("<repo>", r.Sandbox))
		}
		if !c.seeded() {
			fmt.Fprintf(w, "HOME %s: %s\n", homeKey(r), homeActs(r))
		}
	}
	for _, key := range r.clientKeys() {
		c := r.Clients[key]
		flags := c.Flags
		if flags == nil {
			flags = []string{}
		}
		// The program and start: false print only when the client has them.
		extra := ""
		if c.Program != "" {
			program, err := expandText(c.Program, sc)
			if err != nil {
				return fmt.Errorf("client %s: program: %w", key, err)
			}
			extra += " program=" + program
		}
		if !c.starts() {
			extra += " start=false"
		}
		fmt.Fprintf(w, "CLIENT %s %s %s%s\n", key, c.Name, encodeTree(nil, flags), extra)
	}
	for i := range r.Files {
		tree, err := structTree(reflect.ValueOf(&r.Files[i]).Elem(), sc)
		if err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
		fmt.Fprintf(w, "FILE %s\n", encodeTree(nil, tree))
	}
	for _, list := range []struct {
		label, place string
		steps        []Step
	}{{"STEP", "step", r.Steps}, {"CLEANUP", "cleanup step", r.Cleanup}} {
		for i := range list.steps {
			s := &list.steps[i]
			tree, err := structTree(reflect.ValueOf(s.inner()).Elem(), sc, "kind")
			if err != nil {
				return placeError(list.place, i, s, err)
			}
			fmt.Fprintf(w, "%s %d %s %s\n", list.label, i+1, s.Kind, encodeTree(nil, tree))
		}
	}
	return nil
}
