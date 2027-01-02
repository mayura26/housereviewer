package models

type Status string

const (
	StatusPass    Status = "PASS"
	StatusFail    Status = "FAIL"
	StatusUnknown Status = "UNKNOWN"

	InspectionStatusNo        = "no"
	InspectionStatusContacted = "contacted"
	InspectionStatusBooked    = "booked"
	InspectionStatusComplete  = "complete"
)

func NormalizeInspectionStatus(value string) string {
	switch value {
	case InspectionStatusContacted, InspectionStatusBooked, InspectionStatusComplete:
		return value
	default:
		return InspectionStatusNo
	}
}

func ValidInspectionStatus(value string) bool {
	switch value {
	case InspectionStatusNo, InspectionStatusContacted, InspectionStatusBooked, InspectionStatusComplete:
		return true
	default:
		return false
	}
}

func InspectionStatusFromBooked(booked bool) string {
	if booked {
		return InspectionStatusBooked
	}
	return InspectionStatusNo
}

func InspectionBookedFromStatus(status string) bool {
	switch NormalizeInspectionStatus(status) {
	case InspectionStatusBooked, InspectionStatusComplete:
		return true
	default:
		return false
	}
}

type Rental struct {
	ID                 string          `json:"id"`
	URL                string          `json:"url"`
	Source             string          `json:"source"`
	Address            string          `json:"address"`
	Suburb             string          `json:"suburb"`
	WeeklyRent         *float64        `json:"weeklyRent"`
	Bedrooms           *float64        `json:"bedrooms"`
	Bathrooms          *float64        `json:"bathrooms"`
	Parking            *float64        `json:"parking"`
	HasStudy           *bool           `json:"hasStudy"`
	Furnished          string          `json:"furnished"`
	Availability       string          `json:"availability"`
	LeaseDuration      string          `json:"leaseDuration"`
	FloorArea          *float64        `json:"floorArea"`
	ListingTitle       string          `json:"listingTitle"`
	ListingDescription string          `json:"listingDescription"`
	ListingJSON        string          `json:"listingJson,omitempty"`
	RawExtract         string          `json:"rawExtract,omitempty"`
	ScrapeStatus       string          `json:"scrapeStatus"`
	ScrapeError        string          `json:"scrapeError,omitempty"`
	InspectionDate     string          `json:"inspectionDate"`
	InspectionStatus   string          `json:"inspectionStatus"`
	ImageURL           string          `json:"imageUrl"`
	InspectionTimes    []string        `json:"inspectionTimes"`
	FloorPlanURL       string          `json:"floorPlanUrl"`
	FloorPlanStored    bool            `json:"floorPlanStored"`
	FloorPlanLayout    FloorPlanLayout `json:"floorPlanLayout"`
	Notes              string          `json:"notes"`
	Score              *float64        `json:"score"`
	ScoreProvisional   bool            `json:"scoreProvisional"`
	UnmetCount         int             `json:"unmetCount"`
	MissingCount       int             `json:"missingCount"`
	Recommendation     string          `json:"recommendation"`
	Strengths          string          `json:"strengths"`
	Concerns           string          `json:"concerns"`
	CreatedAt          string          `json:"createdAt"`
	UpdatedAt          string          `json:"updatedAt"`
	Rank               *int            `json:"rank"`
}

type ChecklistItem struct {
	ID             string `json:"id"`
	RentalID       string `json:"rentalId"`
	Section        string `json:"section"`
	Key            string `json:"key"`
	Label          string `json:"label"`
	Essential      bool   `json:"essential"`
	InspectionOnly bool   `json:"inspectionOnly"`
	Status         Status `json:"status"`
	Source         string `json:"source"`
	Note           string `json:"note"`
	SortOrder      int    `json:"sortOrder"`
}

type Metric struct {
	ID       string   `json:"id"`
	RentalID string   `json:"rentalId"`
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Value    string   `json:"value"`
	Unit     string   `json:"unit"`
	Ideal    string   `json:"ideal"`
	Note     string   `json:"note"`
	Kind     string   `json:"kind,omitempty"`
	Section  string   `json:"section,omitempty"`
	Options  []string `json:"options,omitempty"`
}

type Flag struct {
	ID       string `json:"id"`
	RentalID string `json:"rentalId"`
	Type     string `json:"type"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Reason   string `json:"reason"`
	Source   string `json:"source"`
}

type ScoreBreakdown struct {
	RentalID          string   `json:"rentalId"`
	SpaceLayout       *float64 `json:"spaceLayout"`
	LocationCommutes  *float64 `json:"locationCommutes"`
	ValueForMoney     *float64 `json:"valueForMoney"`
	LightOutdoor      *float64 `json:"lightOutdoor"`
	ConditionComfort  *float64 `json:"conditionComfort"`
	BuildingAmenities *float64 `json:"buildingAmenities"`
	Total             *float64 `json:"total"`
	Provisional       bool     `json:"provisional"`
	Notes             string   `json:"notes"`
	UpdatedAt         string   `json:"updatedAt"`
}

type ChatThread struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	RentalIDs []string `json:"rentalIds"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

type ChatMessage struct {
	ID        string `json:"id"`
	ThreadID  string `json:"threadId"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
}

type RentalDetail struct {
	Rental    Rental          `json:"rental"`
	Checklist []ChecklistItem `json:"checklist"`
	Metrics   []Metric        `json:"metrics"`
	Flags     []Flag          `json:"flags"`
	Score     *ScoreBreakdown `json:"score"`
}

type ListingFacts struct {
	Address            string   `json:"address"`
	Suburb             string   `json:"suburb"`
	WeeklyRent         *float64 `json:"weeklyRent"`
	Bedrooms           *float64 `json:"bedrooms"`
	Bathrooms          *float64 `json:"bathrooms"`
	Parking            *float64 `json:"parking"`
	HasStudy           *bool    `json:"hasStudy"`
	Furnished          *bool    `json:"furnished"`
	Availability       string   `json:"availability"`
	LeaseDuration      string   `json:"leaseDuration"`
	FloorArea          *float64 `json:"floorArea"`
	HasBathtub         *bool    `json:"hasBathtub"`
	HasAirConditioning *bool    `json:"hasAirConditioning"`
	HasSecureParking   *bool    `json:"hasSecureParking"`
	HasInternalLaundry *bool    `json:"hasInternalLaundry"`
	HasBalcony         *bool    `json:"hasBalcony"`
	HasPool            *bool    `json:"hasPool"`
	HasWasher          *bool    `json:"hasWasher"`
	HasDryer           *bool    `json:"hasDryer"`
	HasDishwasher      *bool    `json:"hasDishwasher"`
	NBN                string   `json:"nbn"`
	ListingTitle       string   `json:"listingTitle"`
	ListingDescription string   `json:"listingDescription"`
	Features           []string `json:"features"`
	ImageURL           string   `json:"imageUrl"`
	InspectionTimes    []string `json:"inspectionTimes"`
	FloorPlanURL       string   `json:"floorPlanUrl"`
}

type FurnitureItem struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	WidthM    float64 `json:"widthM"`
	DepthM    float64 `json:"depthM"`
	Builtin   bool    `json:"builtin"`
	SortOrder int     `json:"sortOrder"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

type FloorPlanCalibration struct {
	X1     float64 `json:"x1"`
	Y1     float64 `json:"y1"`
	X2     float64 `json:"x2"`
	Y2     float64 `json:"y2"`
	Metres float64 `json:"metres"`
}

type FloorPlanPlacement struct {
	ID          string  `json:"id"`
	FurnitureID string  `json:"furnitureId"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Rotation    int     `json:"rotation"`
}

type FloorPlanLayout struct {
	Calibration *FloorPlanCalibration `json:"calibration"`
	Placements  []FloorPlanPlacement  `json:"placements"`
}

func EmptyFloorPlanLayout() FloorPlanLayout {
	return FloorPlanLayout{Placements: []FloorPlanPlacement{}}
}
