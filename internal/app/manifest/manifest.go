// Package manifest is the composition root: the only code that names more
// than one policy, and orders them.
package manifest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/caelyreth/incipit/internal/editor/policies/blocks"
	"github.com/caelyreth/incipit/internal/editor/policies/cjk"
	"github.com/caelyreth/incipit/internal/editor/policies/code"
	"github.com/caelyreth/incipit/internal/editor/policies/core"
	"github.com/caelyreth/incipit/internal/editor/policies/deletion"
	"github.com/caelyreth/incipit/internal/editor/policies/feedback"
	"github.com/caelyreth/incipit/internal/editor/policies/figures"
	"github.com/caelyreth/incipit/internal/editor/policies/find"
	"github.com/caelyreth/incipit/internal/editor/policies/formats"
	"github.com/caelyreth/incipit/internal/editor/policies/formulas"
	"github.com/caelyreth/incipit/internal/editor/policies/guides"
	"github.com/caelyreth/incipit/internal/editor/policies/history"
	"github.com/caelyreth/incipit/internal/editor/policies/lists"
	"github.com/caelyreth/incipit/internal/editor/policies/markdown"
	"github.com/caelyreth/incipit/internal/editor/policies/navigation"
	"github.com/caelyreth/incipit/internal/editor/policies/notation"
	outlinepolicy "github.com/caelyreth/incipit/internal/editor/policies/outline"
	"github.com/caelyreth/incipit/internal/editor/policies/pairs"
	"github.com/caelyreth/incipit/internal/editor/policies/scopes"
	"github.com/caelyreth/incipit/internal/editor/policies/slash"
	"github.com/caelyreth/incipit/internal/editor/policies/spelling"
	"github.com/caelyreth/incipit/internal/editor/policies/statistics"
	"github.com/caelyreth/incipit/internal/editor/policies/tables"
	"github.com/caelyreth/incipit/internal/editor/policies/tags"
	"github.com/caelyreth/incipit/internal/editor/policies/typography"
	"github.com/caelyreth/incipit/internal/editor/policies/words"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// Manifest lists the product's policies.
//
// TODO(policies): once pairs spell a typed '*', markdown must take
// precedence over pairs for that character.
var Manifest = policy.Manifest{
	Enabled: []*policy.Policy{core.Policy, notation.Policy, pairs.Policy, markdown.Policy, formulas.Policy,
		typography.Policy, cjk.Policy, navigation.Policy, scopes.Policy, deletion.Policy, formats.Policy,
		blocks.Policy, code.Policy, lists.Policy, figures.Policy, tables.Policy, tags.Policy, slash.Policy, words.Policy, spelling.Policy, history.Policy, feedback.Policy, find.Policy, guides.Policy,
		statistics.Policy, outlinepolicy.Policy},
	Profile: profile.Profile,
	Resolve: []policy.Order{
		// Return in a code block's closing fence leaves the block before
		// the code's indents its new line.
		policy.Over(notation.Policy, code.Policy, vocab.IntentBreak),
		// A double click in a code block's opening fence selects the fence's
		// run, its backticks or info string, not a word of the code.
		policy.Over(notation.Policy, words.Policy, vocab.IntentPlace),
		// Autocorrect finishes a word before typography shapes trailing
		// punctuation.
		policy.RunsBefore(spelling.Policy, typography.Policy, policy.PhaseCharacters),
	},
}

var (
	// Checked has every program compiled check that each rewrite's edits are
	// of the kinds it declares it Produces (§11.14): the app sets it in
	// development builds, and tests ask for it by Compile's strict.
	Checked      bool
	compileMu    sync.Mutex
	compileCache = map[string]*policy.Program{}
)

const maxCompileCacheEntries = 128

func compileCacheKey(strict bool, values policy.Values) (string, bool) {
	var sb strings.Builder
	if strict {
		sb.WriteString("1;")
	} else {
		sb.WriteString("0;")
	}
	sb.WriteString(strconv.FormatUint(spelling.CheckerEpoch(), 10))
	sb.WriteByte(';')
	if len(values) == 0 {
		return sb.String(), true
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteByte('=')
		switch v := values[k].(type) {
		case nil:
			sb.WriteString("n;")
		case bool:
			if v {
				sb.WriteString("b1;")
			} else {
				sb.WriteString("b0;")
			}
		case string:
			sb.WriteString("s")
			sb.WriteString(strconv.Itoa(len(v)))
			sb.WriteByte(':')
			sb.WriteString(v)
			sb.WriteByte(';')
		case int:
			sb.WriteString("i")
			sb.WriteString(strconv.Itoa(v))
			sb.WriteByte(';')
		case int64:
			sb.WriteString("i64:")
			sb.WriteString(strconv.FormatInt(v, 10))
			sb.WriteByte(';')
		case uint:
			sb.WriteString("u")
			sb.WriteString(strconv.FormatUint(uint64(v), 10))
			sb.WriteByte(';')
		case uint64:
			sb.WriteString("u64:")
			sb.WriteString(strconv.FormatUint(v, 10))
			sb.WriteByte(';')
		case float32:
			sb.WriteString("f32:")
			sb.WriteString(fmt.Sprint(v))
			sb.WriteByte(';')
		case float64:
			sb.WriteString("f64:")
			sb.WriteString(fmt.Sprint(v))
			sb.WriteByte(';')
		default:
			return "", false
		}
	}
	return sb.String(), true
}

// Compile builds the program for settings values, checked where strict
// asks it or Checked is set.
func Compile(values policy.Values, strict bool) (*policy.Program, error) {
	compileMu.Lock()
	defer compileMu.Unlock()
	effStrict := strict || Checked
	key, cacheable := compileCacheKey(effStrict, values)
	if cacheable {
		if prog, ok := compileCache[key]; ok {
			return prog, nil
		}
	}
	m := Manifest
	m.Strict = effStrict
	prog, err := policy.Compile(m, values)
	if err == nil && cacheable {
		if len(compileCache) >= maxCompileCacheEntries {
			clear(compileCache)
		}
		compileCache[key] = prog
	}
	return prog, err
}
