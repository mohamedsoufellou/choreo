package core

// StepType identifies a Maestro flow command.
type StepType string

// Step is the minimal command surface drivers execute.
type Step interface {
	Type() StepType
	IsOptional() bool
	Label() string
	Describe() string
}
