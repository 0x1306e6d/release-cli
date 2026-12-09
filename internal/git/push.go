package git

import "fmt"

// Push pushes the current branch and any specified tags to origin.
func Push(dir string, tags ...string) error {
	return PushWithOptions(dir, "origin", nil, tags...)
}

// PushWithOptions pushes the current branch and tags according to a release policy.
func PushWithOptions(dir, remote string, options []string, tags ...string) error {
	refs := []string{"HEAD"}
	for _, tag := range tags {
		if tag != "" {
			refs = append(refs, tag)
		}
	}
	args := []string{"push"}
	if len(refs) > 1 {
		args = append(args, "--atomic")
	}
	args = append(args, options...)
	args = append(args, remote)
	args = append(args, refs...)
	if _, err := run(dir, args...); err != nil {
		return fmt.Errorf("pushing to remote: %w", err)
	}
	return nil
}
