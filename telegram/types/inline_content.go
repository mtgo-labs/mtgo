package types

import (
	"fmt"

	"github.com/mtgo-labs/mtgo/tg"
)

// InlineMessageContent is the message an inline result sends when the user
// chooses it. The inline result builders take it in place of their caption
// fields, and every Input*MessageContent type implements it.
type InlineMessageContent interface {
	// InlineMessageTL builds the message, attaching replyMarkup when it is
	// not nil. It reports text that cannot be parsed in its ParseMode.
	InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error)
}

// InlineMessageTL builds the content of its Type: text, a location, a venue
// or a contact. A Type outside these four is an error: an invoice is not a
// message an inline result can send.
func (c *InputMessageContent) InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error) {
	switch c.Type {
	case InputContentText:
		return (&InputTextMessageContent{
			Text:           c.Text,
			ParseMode:      c.ParseMode,
			DisablePreview: c.DisablePreview,
			Entities:       c.Entities,
		}).InlineMessageTL(replyMarkup)
	case InputContentLocation:
		return (&InputLocationMessageContent{
			Latitude:           c.Latitude,
			Longitude:          c.Longitude,
			Heading:            c.Heading,
			Period:             c.Period,
			ProximityRadius:    c.ProximityRadius,
			HorizontalAccuracy: c.HorizontalAccuracy,
		}).InlineMessageTL(replyMarkup)
	case InputContentVenue:
		return (&InputVenueMessageContent{
			Latitude:  c.Latitude,
			Longitude: c.Longitude,
			Title:     c.Title,
			Address:   c.Address,
			Provider:  c.Provider,
			VenueID:   c.VenueID,
			VenueType: c.VenueType,
		}).InlineMessageTL(replyMarkup)
	case InputContentContact:
		return (&InputContactMessageContent{
			PhoneNumber: c.PhoneNumber,
			FirstName:   c.FirstName,
			LastName:    c.LastName,
			VCard:       c.VCard,
		}).InlineMessageTL(replyMarkup)
	}
	return nil, fmt.Errorf("input message content type %q is not one of %q, %q, %q, %q",
		c.Type, InputContentText, InputContentLocation, InputContentVenue, InputContentContact)
}

// InlineMessageTL builds a text message.
func (c *InputTextMessageContent) InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error) {
	message, entities, err := inlineParseText(c.ParseMode, c.Text, c.Entities)
	if err != nil {
		return nil, err
	}
	return &tg.InputBotInlineMessageText{
		NoWebpage:   c.DisablePreview,
		Message:     message,
		Entities:    entities,
		ReplyMarkup: replyMarkup,
	}, nil
}

// InlineMessageTL builds a location message, live when Period is set.
func (c *InputLocationMessageContent) InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error) {
	return &tg.InputBotInlineMessageMediaGeo{
		GeoPoint: &tg.InputGeoPoint{
			Lat:            c.Latitude,
			Long:           c.Longitude,
			AccuracyRadius: c.HorizontalAccuracy,
		},
		Heading:                     c.Heading,
		Period:                      c.Period,
		ProximityNotificationRadius: c.ProximityRadius,
		ReplyMarkup:                 replyMarkup,
	}, nil
}

// InlineMessageTL builds a venue message.
func (c *InputVenueMessageContent) InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error) {
	return &tg.InputBotInlineMessageMediaVenue{
		GeoPoint:    &tg.InputGeoPoint{Lat: c.Latitude, Long: c.Longitude},
		Title:       c.Title,
		Address:     c.Address,
		Provider:    c.Provider,
		VenueID:     c.VenueID,
		VenueType:   c.VenueType,
		ReplyMarkup: replyMarkup,
	}, nil
}

// InlineMessageTL builds a contact message.
func (c *InputContactMessageContent) InlineMessageTL(replyMarkup tg.ReplyMarkupClass) (tg.InputBotInlineMessageClass, error) {
	return &tg.InputBotInlineMessageMediaContact{
		PhoneNumber: c.PhoneNumber,
		FirstName:   c.FirstName,
		LastName:    c.LastName,
		Vcard:       c.VCard,
		ReplyMarkup: replyMarkup,
	}, nil
}
