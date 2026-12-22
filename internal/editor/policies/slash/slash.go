// Package slash is the slash-command policy: typing "/" at the start of a
// line opens the page's slash command picker to switch block format or insert
// a block. The policy exposes an independent setting switch in Editor settings
// and clears the typed "/..." prefix cleanly when a command is picked.
package slash

import (
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// ID is the policy's id.
const ID = "slash"

// Policy is the slash-command policy.
var Policy = policy.Define(ID, func(p *policy.P) {
	policy.On(p, "pick", policy.Intent[profile.PickSlash](), policy.Slot.Inside(), pick)
}, policy.Label("policies.slash"), policy.Description("policies.slash.description"))

// pick removes the leading "/..." query up to in.To and leaves the caret at
// the start of the block so the picked block or insert command acts there.
func pick(c *policy.Ctx, in profile.PickSlash, at policy.At[doc.SlotRef]) policy.Result {
	if in.To <= 0 {
		return policy.Pass
	}
	ref := at.Slot
	n, ok := c.Doc().Node(ref.Node)
	if !ok {
		return policy.Pass
	}
	content := n.Slot(ref.Slot).Content()
	to := min(in.To, content.Len())
	if to <= 0 || content.FlatRange(0, 1) != "/" {
		return policy.Pass
	}
	res := policy.Do(vocab.Ops(doc.EditText{At: ref, From: 0, To: to}))
	res.Then = func(doc.Reader) doc.Selection { return doc.Collapsed(doc.CaretAt(doc.At(ref, 0))) }
	return res
}
