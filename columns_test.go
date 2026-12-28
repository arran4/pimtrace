package pimtrace

import (
	"errors"
	"reflect"
	"testing"
)

func TestResolveColumnNames(t *testing.T) {
	tests := []struct {
		name    string
		raw     []string
		policy  CollisionPolicy
		want    []string
		wantErr error
	}{
		{
			name:   "unique columns unchanged",
			raw:    []string{"Name", "Amount", "Date"},
			policy: CollisionPolicyBestEffort,
			want:   []string{"Name", "Amount", "Date"},
		},
		{
			name:   "triple duplicate gets position-based suffixes",
			raw:    []string{"Amount", "Amount", "Amount"},
			policy: CollisionPolicyBestEffort,
			want:   []string{"Amount", "Amount_2", "Amount_3"},
		},
		{
			name:   "suffix collision skips pre-existing Amount_2",
			raw:    []string{"Amount", "Amount", "Amount_2"},
			policy: CollisionPolicyBestEffort,
			want:   []string{"Amount", "Amount_3", "Amount_2"},
		},
		{
			name:   "rename policy resolves deterministically",
			raw:    []string{"Col", "Col"},
			policy: CollisionPolicyRename,
			want:   []string{"Col", "Col_2"},
		},
		{
			name:    "strict policy rejects duplicate",
			raw:     []string{"Amount", "Name", "Amount"},
			policy:  CollisionPolicyStrict,
			wantErr: ErrDuplicateColumn,
		},
		{
			name:   "empty input returns nil",
			raw:    nil,
			policy: CollisionPolicyStrict,
			want:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveColumnNames(tc.raw, tc.policy)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("ResolveColumnNames(%v, %s) error = %v, want %v", tc.raw, tc.policy, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
