package commonv1_test

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	commonv1 "go.ralva.dev/lib/protobuf/gen/go/ralvarezdev/common/v1"
)

func ExampleDate() {
	raw, err := proto.Marshal(&commonv1.Date{Year: 2026, Month: 11, Day: 20})
	fmt.Println(len(raw), err)
	// Output: 7 <nil>
}
