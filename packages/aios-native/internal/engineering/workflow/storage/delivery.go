package storage

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func DeliveryID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if !regexp.MustCompile(`^[a-zA-Z0-9._-]+$`).MatchString(id) {
		if id == "" {
			id = "(empty)"
		}
		return "", fmt.Errorf("invalid long-running delivery id: %s", id)
	}
	return id, nil
}
func deliveryResult(result p.Value) (p.Value, error) {
	if result.Kind != p.ObjectKind {
		return p.Value{}, fmt.Errorf("long-running delivery store requires a Rex result")
	}
	if p.S(result.Get("ledger").Get("kind")) != "rex.long-running-delivery.v1" {
		return p.Value{}, fmt.Errorf("long-running delivery store requires a Rex long-running ledger")
	}
	if result.Get("decision").Kind != p.ObjectKind {
		return p.Value{}, fmt.Errorf("long-running delivery store requires a Rex decision")
	}
	return p.Object("ledger", result.Get("ledger"), "decision", result.Get("decision")), nil
}
func (s *Store) SaveDelivery(id string, result p.Value) (p.Value, error) {
	id, err := DeliveryID(id)
	if err != nil {
		return p.Value{}, err
	}
	normalized, err := deliveryResult(result)
	if err != nil {
		return p.Value{}, err
	}
	record := p.Object("schemaVersion", 1, "kind", "aios.rex-long-running-delivery.v1", "deliveryId", id, "ledger", normalized.Get("ledger"), "decision", normalized.Get("decision"))
	err = Atomic(s.Path(".aios", "workflow-activations", "long-running-deliveries", id+".json"), append(p.Bytes(record, 2), '\n'))
	return normalized, err
}
func (s *Store) ReadDelivery(id string) (p.Value, error) {
	id, err := DeliveryID(id)
	if err != nil {
		return p.Value{}, err
	}
	target := s.Path(".aios", "workflow-activations", "long-running-deliveries", id+".json")
	raw, err := os.ReadFile(target)
	if os.IsNotExist(err) {
		return p.Null(), nil
	}
	if err != nil {
		return p.Value{}, fmt.Errorf("invalid long-running delivery record: %s: %w", target, err)
	}
	record, err := p.Parse(raw)
	if err != nil {
		return record, fmt.Errorf("invalid long-running delivery record: %s: %w", target, err)
	}
	if p.S(record.Get("kind")) != "aios.rex-long-running-delivery.v1" || record.Get("schemaVersion").Kind != p.NumberKind || record.Get("schemaVersion").Num != 1 {
		return p.Value{}, fmt.Errorf("invalid long-running delivery record: %s", target)
	}
	if p.S(record.Get("deliveryId")) != id {
		return p.Value{}, fmt.Errorf("long-running delivery record does not match requested id: %s", target)
	}
	return deliveryResult(record)
}
