package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/ui"
)

// The library answers at the speed of a click: the field is something
// the hand drives over and over, so its motion only says where things went
// and gets out of the way. Settings and the page keep their own pace.
//
// Motion moves, scales, fades and tints; text keeps its layout while its
// transform carries it between places.
// motionArm turns a button to ask for its second click.
const motionArm = components.MotionQuick

func listSpring(animate bool) ui.SpringSpec {
	if !animate {
		return ui.SpringSpec{Instant: true}
	}
	return components.Glide(components.MotionNormal)
}

func unfoldSpring(animate bool) ui.SpringSpec {
	return listSpring(animate)
}

func popTransitionSpec(animate bool) rtmotion.TransitionSpec {
	if !animate {
		return rtmotion.TransitionSpec{Instant: true}
	}
	return rtmotion.TransitionSpec{
		Duration: components.MotionPanel,
		Curve:    components.SettleEase,
	}
}
