package supervisor

// HistoricalGap records an actual original-Job notification whose PID was
// unavailable when observed. It never represents a retained process identity.
type HistoricalGap struct {
	PID       uint32 `json:"pid"`
	ErrorCode uint32 `json:"errorCode"`
}

type JobObservationPhase string

const (
	ObserveLive          JobObservationPhase = "live"
	ObserveDeferred      JobObservationPhase = "deferred-unobserved"
	ObserveFrozenCurrent JobObservationPhase = "frozen-current"
)

// JobProof separates original-Job resource cleanup from historical HANDLE
// coverage. Only the Windows owner produces this immutable completion record.
type JobProof struct {
	Authority               string              `json:"authority"`
	ResourceClean           bool                `json:"resourceClean"`
	JobClosed               bool                `json:"jobClosed"`
	Frozen                  bool                `json:"frozen"`
	InventorySealed         bool                `json:"inventorySealed"`
	AccountingObserved      bool                `json:"accountingObserved"`
	FinalAccountingObserved bool                `json:"finalAccountingObserved"`
	MembershipStable        bool                `json:"membershipStable"`
	TotalProcesses          uint32              `json:"totalProcesses"`
	FinalTotalProcesses     uint32              `json:"finalTotalProcesses"`
	FinalActiveProcesses    uint32              `json:"finalActiveProcesses"`
	HeldHandles             uint32              `json:"heldHandles"`
	VerifiedHeldHandles     uint32              `json:"verifiedHeldHandles"`
	SignaledHeldHandles     uint32              `json:"signaledHeldHandles"`
	BirthNotifications      uint32              `json:"birthNotifications"`
	HistoricalCoverage      string              `json:"historicalCoverage"`
	UnavailableHistorical   []HistoricalGap     `json:"unavailableHistorical"`
	ObservationPhase        JobObservationPhase `json:"observationPhase"`
	UnobservedHistorical    uint32              `json:"unobservedHistorical"`
}

// Snapshot returns caller-owned facts, including independent historical-gap
// storage. A nil receiver preserves the absence of Windows proof on POSIX.
func (proof *JobProof) Snapshot() *JobProof {
	if proof == nil {
		return nil
	}
	result := *proof
	if proof.UnavailableHistorical != nil {
		result.UnavailableHistorical = make([]HistoricalGap, len(proof.UnavailableHistorical))
		copy(result.UnavailableHistorical, proof.UnavailableHistorical)
	}
	return &result
}
