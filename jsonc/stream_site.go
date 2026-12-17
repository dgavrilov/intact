package jsonc

// entry records the bounds of the gaps on either side of a member. For an
// array, start is the value's own start. A zero comma means no separator.
type entry struct {
	start, keyEnd int
	prev, next    int
	comma, index  int
}
