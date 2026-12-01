// Package store preserves the public Memo persistence API. Canonical owns its
// implementation; aliases retain the exact Store methods and public value types.
package store

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/canonical"
	"time"
)

type Config = canonical.Config
type Error = canonical.Error
type Event = canonical.Event
type EventView = canonical.EventView
type JSONLView = canonical.JSONLView
type LegacyInput = canonical.LegacyInput
type ParseIssue = canonical.ParseIssue
type PinnedEntry = canonical.PinnedEntry
type PinnedLine = canonical.PinnedLine
type PinnedOptions = canonical.PinnedOptions
type PinnedReceipt = canonical.PinnedReceipt
type ReadOptions = canonical.ReadOptions
type RenderedPinned = canonical.RenderedPinned
type StorageConfig = canonical.StorageConfig
type StorageView = canonical.StorageView
type Store = canonical.Store
type StoreCount = canonical.StoreCount

func Open(cfg Config) (*Store, error) {
	return canonical.Open(cfg)
}

func ISOTimeValue(millis float64) (string, error) {
	return canonical.ISOTimeValue(millis)
}

func CreateEvent(storage string, fields Event) (Event, error) {
	return canonical.CreateEvent(storage, fields)
}

func ReadJSONL(ctx context.Context, file string, tolerateMalformed bool) (JSONLView, error) {
	return canonical.ReadJSONL(ctx, file, tolerateMalformed)
}

func FormatISO(t time.Time) string {
	return canonical.FormatISO(t)
}

func NormalizeISO(v any) string {
	return canonical.NormalizeISO(v)
}

func CanSupersedeEvent(source, target Event) bool {
	return canonical.CanSupersedeEvent(source, target)
}

func FilterTemporal(events []Event, asOf string, includeInvalid bool) []Event {
	return canonical.FilterTemporal(events, asOf, includeInvalid)
}

func ProvenanceDocument(raw any) any {
	return canonical.ProvenanceDocument(raw)
}

func NormalizeRuntimeIdentity(raw any) Event {
	return canonical.NormalizeRuntimeIdentity(raw)
}

func StoredProvenance(raw any) Event {
	return canonical.StoredProvenance(raw)
}

func ClaimStatus(raw any, provenance Event) string {
	return canonical.ClaimStatus(raw, provenance)
}

func BuildAuthority(raw any, scope, agent string) Event {
	return canonical.BuildAuthority(raw, scope, agent)
}

func PartitionSupersedes(source Event, events []Event) ([]string, []Event) {
	return canonical.PartitionSupersedes(source, events)
}

func SupersedeDenials(raw any) []Event {
	return canonical.SupersedeDenials(raw)
}

func NormalizeSpace(v string) string {
	return canonical.NormalizeSpace(v)
}

func NormalizeAgent(v string) string {
	return canonical.NormalizeAgent(v)
}

func NormalizeScope(v string) (string, error) {
	return canonical.NormalizeScope(v)
}

func NormalizeStorage(v string) (string, error) {
	return canonical.NormalizeStorage(v)
}

func SanitizeSpace(v string) string {
	return canonical.SanitizeSpace(v)
}

func LengthUTF16(s string) int {
	return canonical.LengthUTF16(s)
}

func SliceUTF16(s string, start, end int) string {
	return canonical.SliceUTF16(s, start, end)
}

func NormalizeLimit(value any, fallback float64) float64 {
	return canonical.NormalizeLimit(value, fallback)
}

func NormalizeEvents(rows []any, storage string) ([]Event, error) {
	return canonical.NormalizeEvents(rows, storage)
}

func Fields(value any) map[string]any {
	return canonical.Fields(value)
}

func Refs(value any) []string {
	return canonical.Refs(value)
}

func Supersedes(value any) []string {
	return canonical.Supersedes(value)
}

func NewLegacyEvent(storage string, input LegacyInput) (Event, bool, error) {
	return canonical.NewLegacyEvent(storage, input)
}

func SortEventsAscending(events []Event, icuDirectory string) ([]Event, error) {
	return canonical.SortEventsAscending(events, icuDirectory)
}

func NormalizePinnedContent(content string) string {
	return canonical.NormalizePinnedContent(content)
}

func PinnedContentHash(content string) string {
	return canonical.PinnedContentHash(content)
}

func ClampPinnedMaxChars(n int) int {
	return canonical.ClampPinnedMaxChars(n)
}

func SelectPinnedWindow(entries []string, limit int) []string {
	return canonical.SelectPinnedWindow(entries, limit)
}

func SelectPinnedWindowSource(entries []string, limit float64) []string {
	return canonical.SelectPinnedWindowSource(entries, limit)
}

func RenderPinned(content string, maxChars int) RenderedPinned {
	return canonical.RenderPinned(content, maxChars)
}

func PinnedServeReceipt(content string, maxChars int) PinnedReceipt {
	return canonical.PinnedServeReceipt(content, maxChars)
}
