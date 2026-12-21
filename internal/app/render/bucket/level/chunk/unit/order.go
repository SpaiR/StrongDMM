package unit

// This file implements the rules BYOND uses to decide which of two atoms on the map is drawn first so it is faithfully ordered to how it actually looks in-game and not
// sddm logic
//
// Coordinates are the physical ones, the same BYOND uses for the world:
// X east, Y grows to north.
// The sprite area is a rectangle from ViewBounds().X1/Y1 (the bottom left corner)
// to ViewBounds().X2/Y2 (the top right corner).

//  1. If the icons don't visually overlap, they don't care which goes first.
//  2. If the icons do not overlap on the physical Y axis, whichever one is further back is drawn first.
//  3. If one has a lower layer, it's drawn first.
//  4. If one's "near" edge (physical Y) is closer to the top of the screen than the other, it gets drawn first.
//  5. If one's center is left of the other, it's drawn first.
//  6. If the two physical bounds are identical, whichever icon came first in the original array order is drawn first.
//  7. All tiebreakers failed so the icons give up and don't care which goes first.
//
// Rules 1 and 2 only tell apart icons which can't visually overlap in the first place,
// so they never affect what is actually visible: any order of such icons suits them.
// That allows to check rules 3-5 for every pair of units, which keeps the comparison
// consistent (rules 1 and 2 alone are not: two icons far apart would "not care" about
// the layer order as well).
// Rule 2 is still honoured implicitly, since the icon which is further back always has
// its near edge closer to the top of the screen (the rule 4 check).

// Compare returns a value < 0 when a has to be drawn before b (b covers a),
// a value > 0 when b has to be drawn before a, and 0 when the order doesn't matter.
//
// Zero is returned for the units which the rules above can't tell apart, so a stable
// sort keeps them in the original order, which is what rules 6 and 7 ask for.
func Compare(a, b Unit) int {
	// 3. A lower layer goes first.
	if a.layer != b.layer {
		if a.layer < b.layer {
			return -1
		}
		return 1
	}

	// 4. The near edge which is closer to the top of the screen goes first.
	// If the icons don't overlap each other on the physical Y axis, this is the icon
	// which is further back, which is what the rule 2 asks for.
	if aNear, bNear := a.nearEdgeY(), b.nearEdgeY(); aNear != bNear {
		if aNear > bNear {
			return -1
		}
		return 1
	}

	// 5. The icon which is left of the other goes first.
	if aCenter, bCenter := a.centerX(), b.centerX(); aCenter != bCenter {
		if aCenter < bCenter {
			return -1
		}
		return 1
	}

	// 6 and 7. Identical bounds keep the original order (a stable sort does that),
	// everything else is free to be drawn in any order.
	return 0
}

// nearEdgeY is the physical Y of the sprite edge which is the closest to the viewer.
// The map is observed from the south, so the near edge is the bottom one.
func (u Unit) nearEdgeY() float32 {
	return u.viewBounds.Y1
}

// centerX is the physical X of the sprite center.
func (u Unit) centerX() float32 {
	return (u.viewBounds.X1 + u.viewBounds.X2) / 2
}
