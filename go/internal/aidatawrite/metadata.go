package aidatawrite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MetadataObjectsPath     = "/v1/metadata/objects/"
	MetadataDescriptionPath = "/v1/metadata/description/"
)

var metadataClasses = [...]string{
	"Константа", "Справочник", "Документ", "РегистрСведений", "РегистрНакопления",
	"РегистрБухгалтерии", "ПланВидовХарактеристик", "ПланСчетов", "ПланВидовРасчета",
	"ПланОбмена", "БизнесПроцесс", "Задача",
}

func metadataClass(value string) string {
	for _, class := range metadataClasses {
		if strings.EqualFold(value, class) {
			return class
		}
	}
	return ""
}

func rootMetadataIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, character := range name {
		if !unicode.IsLetter(character) && !(i > 0 && (character == '_' || character >= '0' && character <= '9')) {
			return false
		}
	}
	return true
}

// ListMetadataObjects calls only the fixed metadata list route. Listing is not
// write admission and includes objects outside the MCP write surface.
func (c *Client) ListMetadataObjects(ctx context.Context, class string) (any, *LocalError) {
	canonical := metadataClass(class)
	if canonical == "" {
		return nil, invalidArgument("class must name a supported root metadata class.")
	}
	object, localError := c.metadataGET(ctx, MetadataObjectsPath, "class", class)
	if localError != nil {
		return nil, localError
	}
	items, ok := object["items"].([]any)
	if !ok {
		return nil, invalidResponseStatus(http.StatusOK)
	}
	result := make([]any, 0, len(items))
	for _, item := range items {
		projected, ok := projectMetadata(item, metadataIdentityShape)
		if !ok || !metadataIdentityMatches(projected, canonical, "") {
			return nil, invalidResponseStatus(http.StatusOK)
		}
		result = append(result, projected)
	}
	return map[string]any{"success": true, "items": result}, nil
}

// GetMetadataDescription returns the documented schema, not a row, constant
// value, write schema, or authorization decision.
func (c *Client) GetMetadataDescription(ctx context.Context, metadataName string) (any, *LocalError) {
	class, name, found := strings.Cut(metadataName, ".")
	canonical := metadataClass(class)
	if !found || canonical == "" || !rootMetadataIdentifier(name) || utf8.RuneCountInString(metadataName) > 256 {
		return nil, invalidArgument("metadataName must have the form Класс.Имя for a supported root metadata class.")
	}
	object, localError := c.metadataGET(ctx, MetadataDescriptionPath, "metadataName", metadataName)
	if localError != nil {
		return nil, localError
	}
	projected, ok := projectMetadata(object["object"], metadataDescriptionShape)
	if !ok || !metadataIdentityMatches(projected, canonical, name) {
		return nil, invalidResponseStatus(http.StatusOK)
	}
	result := projected.(map[string]any)
	if result["class"] != canonical || !metadataDescriptionComplete(result, canonical) {
		return nil, invalidResponseStatus(http.StatusOK)
	}
	return map[string]any{"success": true, "object": result}, nil
}

func (c *Client) metadataGET(ctx context.Context, path, key, value string) (map[string]any, *LocalError) {
	query := url.Values{key: {value}}
	response, localError := c.do(ctx, http.MethodGet, path+"?"+query.Encode(), nil, "")
	if localError != nil {
		return nil, readFailure(localError)
	}
	if response.status != http.StatusOK {
		return nil, classifyRefusal(response, routeMetadata, "")
	}
	object, ok := decodeJSONObject(response.body)
	if !ok || object["success"] != true {
		return nil, invalidResponseStatus(response.status)
	}
	return object, nil
}

func metadataIdentityMatches(value any, class, name string) bool {
	object := value.(map[string]any)
	gotName, ok := object["name"].(string)
	if !ok || !rootMetadataIdentifier(gotName) || object["metadataName"] != class+"."+gotName {
		return false
	}
	_, synonymPresent := object["synonym"]
	return synonymPresent && (name == "" || strings.EqualFold(gotName, name))
}

func metadataDescriptionComplete(object map[string]any, class string) bool {
	var required []string
	switch class {
	case "Константа":
		required = []string{"valueType"}
	case "РегистрСведений":
		required = []string{"periodicity", "writeMode", "periodField", "keyFields", "filterFields", "standardAttributes", "dimensions", "resources", "attributes"}
	case "РегистрНакопления", "РегистрБухгалтерии":
		required = []string{"registrarTypes", "standardAttributes", "dimensions", "resources", "attributes"}
	default:
		required = []string{"standardAttributes", "attributes", "tabularSections"}
	}
	for _, key := range required {
		if _, present := object[key]; !present {
			return false
		}
	}
	return true
}

// Metadata projection is deliberately allowlisted at every level. Array order,
// numeric tokens and documented nulls are retained; extra keys are not copied.
// This models those fixed GET responses, not a generic HTTP body passthrough.
type metadataObject map[string]any
type metadataArray struct{ item any }
type metadataNullable struct{ item any }
type metadataNameMap struct{ item any } // workflow's maps keyed by attribute name

type metadataRecord struct {
	members  metadataObject
	required []string
}

const (
	metaString  = "string"
	metaBoolean = "boolean"
	metaInteger = "integer"
)

func projectMetadata(raw, shape any) (any, bool) {
	switch field := shape.(type) {
	case string:
		switch field {
		case metaString:
			_, ok := raw.(string)
			return raw, ok
		case metaBoolean:
			_, ok := raw.(bool)
			return raw, ok
		case metaInteger:
			n, ok := raw.(json.Number)
			if !ok {
				return nil, false
			}
			v, err := n.Int64()
			return n, err == nil && v >= 0
		}
	case metadataNullable:
		if raw == nil {
			return nil, true
		}
		return projectMetadata(raw, field.item)
	case metadataArray:
		array, ok := raw.([]any)
		if !ok {
			return nil, false
		}
		result := make([]any, 0, len(array))
		for _, item := range array {
			value, ok := projectMetadata(item, field.item)
			if !ok {
				return nil, false
			}
			result = append(result, value)
		}
		return result, true
	case metadataRecord:
		projected, ok := projectMetadata(raw, field.members)
		if !ok {
			return nil, false
		}
		object := projected.(map[string]any)
		for _, key := range field.required {
			if _, present := object[key]; !present {
				return nil, false
			}
		}
		return object, true
	case metadataObject:
		object, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		result := make(map[string]any, len(field))
		for key, shape := range field {
			if member, present := object[key]; present {
				value, ok := projectMetadata(member, shape)
				if !ok {
					return nil, false
				}
				result[key] = value
			}
		}
		return result, true
	case metadataNameMap:
		object, ok := raw.(map[string]any)
		if !ok {
			return nil, false
		}
		result := make(map[string]any, len(object))
		for name, member := range object {
			value, ok := projectMetadata(member, field.item)
			if !ok || !rootMetadataIdentifier(name) {
				return nil, false
			}
			result[name] = value
		}
		return result, true
	}
	return nil, false
}

var metadataIdentityShape = metadataObject{
	"name": metaString, "metadataName": metaString, "synonym": metaString,
}

var metadataStrings = metadataArray{metaString}

var metadataTypes = metadataArray{metadataRecord{metadataObject{
	"kind": metaString, "tag": metaString, "values": metadataStrings,
	"referenceType": metaString, "metadataName": metaString, "xmlTypeName": metaString,
	"xmlNamespace": metaString, "presentation": metaString,
	"qualifiers": metadataObject{"length": metaInteger, "allowedLength": metaString,
		"digits": metaInteger, "fractionDigits": metaInteger, "allowedSign": metaString, "dateFractions": metaString},
	// Accounting registerFields uses the same qualifiers at the variant root.
	"length": metaInteger, "allowedLength": metaString, "digits": metaInteger,
	"fractionDigits": metaInteger, "allowedSign": metaString, "dateFractions": metaString,
}, []string{"kind"}}}

var metadataType = metadataRecord{metadataObject{"types": metadataTypes}, []string{"types"}}
var metadataField = metadataRecord{metadataObject{"name": metaString, "synonym": metaString, "type": metadataType}, []string{"name", "synonym", "type"}}
var metadataFields = metadataArray{metadataField}

var metadataDescriptionShape = metadataObject{
	"name": metaString, "metadataName": metaString, "synonym": metaString, "class": metaString,
	"valueType":          metadataType,
	"standardAttributes": metadataFields, "attributes": metadataFields, "dimensions": metadataFields,
	"resources": metadataFields, "addressingAttributes": metadataFields,
	"tabularSections": metadataArray{metadataRecord{metadataObject{"name": metaString, "synonym": metaString,
		"standardAttributes": metadataFields, "attributes": metadataFields}, []string{"name", "synonym", "standardAttributes", "attributes"}}},
	"document":    metadataObject{"writableStandardAttributes": metadataStrings, "nonWritableStandardAttributes": metadataStrings},
	"periodicity": metaString, "writeMode": metaString, "periodField": metadataNullable{metadataField},
	"keyFields": metadataNullable{metadataStrings}, "filterFields": metadataStrings,
	"referenceType": metaString, "typeDescription": metadataObject{"field": metaString, "required": metaBoolean,
		"encoding": metaString, "valueTypes": metadataStrings, "unsupportedValueTypes": metadataStrings, "rule": metaString},
	"registerKind": metaString, "registrarTypes": metadataTypes, "registrarWriteRule": metaString, "lineNumber": metaString,
	"readOnly": metadataStrings, "registrarStateFields": metadataStrings, "writableStandardAttributes": metadataStrings,
	"correspondence": metaBoolean, "chartOfAccounts": metaString, "subkontoPlan": metaString, "maxSubkonto": metaInteger,
	"periodAdjustmentLength": metaInteger, "periodAdjustment": metadataNullable{metaString},
	"accountRule": metaString, "subkontoRule": metaString, "fieldRule": metaString,
	"registerFields": metadataArray{metadataObject{"name": metaString, "role": metaString, "balance": metadataNullable{metaBoolean},
		"side": metadataNullable{metaString}, "accountingFlag": metadataNullable{metaString},
		"subkontoAccountingFlag": metadataNullable{metaString}, "types": metadataTypes}},
	"accountingFlags": metadataStrings, "subkontoAccountingFlags": metadataStrings, "extDimensionAccountingFlags": metadataStrings,
	"codeMask": metaString, "codeLength": metaInteger, "descriptionLength": metaInteger, "checkUnique": metaBoolean,
	"maxExtDimensionCount": metaInteger, "hierarchical": metaBoolean, "extDimensionTypes": metadataNullable{metaString},
	"kindField": metadataNullable{metadataObject{"name": metaString, "type": metaString, "values": metadataStrings}},
	"codeType":  metaString, "codeAllowedLength": metaString, "updateFields": metadataStrings, "updateValueKinds": metadataStrings,
	"codeRule": metaString, "updateRule": metaString, "predefined": metaString, "counters": metaString,
	"family": metaString, "workflow": metadataObject{
		"family": metaString, "referenceType": metaString, "nameField": metaString, "nameKind": metaString,
		"dateField": metaString, "numberField": metaString, "standardFlags": metadataStrings,
		"standardLinks": metadataStrings, "preservedFields": metadataStrings, "createFields": metadataStrings,
		"updateFields": metadataStrings, "addressingFields": metadataStrings,
		"attributeKinds": metadataNameMap{metaString}, "referenceTags": metadataNameMap{metadataStrings},
		"unsupportedFields": metadataArray{metadataObject{"name": metaString, "reason": metaString}},
		"fieldRule":         metaString, "compositeRule": metaString, "numberRule": metaString, "dateRule": metaString,
		"markRule": metaString, "deleteRule": metaString, "hooks": metaString,
	},
}
