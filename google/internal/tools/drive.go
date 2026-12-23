package tools

import "strings"

const (
	docType    = "application/vnd.google-apps.document"
	sheetType  = "application/vnd.google-apps.spreadsheet"
	slidesType = "application/vnd.google-apps.presentation"
)

func shortType(mimeType string) string {
	switch mimeType {
	case docType:
		return "doc"
	case sheetType:
		return "sheet"
	case slidesType:
		return "slides"
	case "application/vnd.google-apps.folder":
		return "folder"
	case "application/pdf":
		return "pdf"
	}
	if index := strings.LastIndex(mimeType, "/"); index >= 0 {
		return mimeType[index+1:]
	}
	return mimeType
}
