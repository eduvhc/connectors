package client

import (
	"errors"
	"strings"
)

const (
	PresenceAvailable = "Available"
	PresenceBusy      = "Busy"
	PresenceAway      = "Away"
	PresenceOffline   = "Offline"

	ActivityAvailable = "Available"
	ActivityBusy      = "Busy"
	ActivityAway      = "Away"
	ActivityOffWork   = "OffWork"
)

var (
	errPresenceAvailabilityRequired = errors.New("presence availability is required")
	outOfOfficeMarkers              = []string{"out of office", "outofoffice", "outofwork"}
)

type PresenceState struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity,omitempty"`
	DeviceType   string `json:"deviceType,omitempty"`
}

type PresenceOverride struct {
	Availability string `json:"availability,omitempty"`
	Activity     string `json:"activity,omitempty"`
	Expiry       string `json:"expiry,omitempty"`
	PublishTime  string `json:"publishTime,omitempty"`
}

type PresenceStatus struct {
	Availability string            `json:"availability"`
	Activity     string            `json:"activity"`
	DeviceType   string            `json:"deviceType,omitempty"`
	Forced       *PresenceOverride `json:"forced,omitempty"`
	OutOfOffice  bool              `json:"outOfOffice"`
}

type presencePayload struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity"`
	DeviceType   string `json:"deviceType"`
	CalendarData *struct {
		IsOutOfOffice bool `json:"isOutOfOffice"`
	} `json:"calendarData"`
	ForcedAvailability *PresenceOverride `json:"forcedAvailability"`
}

type presenceEndpointRequest struct {
	ID           string `json:"id"`
	Activity     string `json:"activity"`
	Availability string `json:"availability"`
	DeviceType   string `json:"deviceType"`
}

type presenceActivityRequest struct {
	EndpointID string `json:"endpointId"`
	IsActive   bool   `json:"isActive"`
}

type presencePreferredRequest struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity,omitempty"`
}

func containsOutOfOffice(value string) bool {
	lower := strings.ToLower(value)
	for _, marker := range outOfOfficeMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func presenceIsOutOfOffice(p presencePayload) bool {
	if p.CalendarData != nil && p.CalendarData.IsOutOfOffice {
		return true
	}
	if containsOutOfOffice(p.Availability) || containsOutOfOffice(p.Activity) {
		return true
	}
	if p.ForcedAvailability != nil {
		return containsOutOfOffice(p.ForcedAvailability.Availability) || containsOutOfOffice(p.ForcedAvailability.Activity)
	}
	return false
}
