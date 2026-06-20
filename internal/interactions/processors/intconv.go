package processors

import "fmt"

const (
	maxInt32 = int64(1<<31 - 1)
	minInt32 = int64(-1 << 31)
)

func checkedInt32(name string, v int) (int32, error) {
	iv := int64(v)
	if iv > maxInt32 || iv < minInt32 {
		return 0, fmt.Errorf("%s overflows int32: %d", name, v)
	}
	//nolint:gosec // G115: bounds-checked above
	return int32(iv), nil
}
