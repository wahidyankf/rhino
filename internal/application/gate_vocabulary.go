package application

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

// The words of the gate context.
const (
	commandGate = repository.CommandGate
	// inputMessage and inputRange are the resolved gate input shapes.
	inputMessage = "message"
	inputRange   = "range"
)
