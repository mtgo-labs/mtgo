package types

import (
	"strings"
	"testing"

	"github.com/mtgo-labs/mtgo/telegram/fileid"
	"github.com/mtgo-labs/mtgo/telegram/params"
	"github.com/mtgo-labs/mtgo/tg"
)

// inlineTestFileID encodes a file id of the given type.
func inlineTestFileID(t *testing.T, fileType fileid.FileType, id, accessHash int64) string {
	t.Helper()
	fileID, err := fileid.Encode(fileid.FileID{Type: fileType, ID: id, AccessHash: accessHash, FileReference: []byte("ref")})
	if err != nil {
		t.Fatalf("encode file id: %v", err)
	}
	return fileID
}

// inlineTestCaption is the caption the URL and cached results share in the
// tests, so that every builder is exercised with parsed text.
func inlineTestCaption() (string, ParseMode, []tg.MessageEntityClass) {
	return "<b>bold</b> plain", params.ParseModeHTML, nil
}

func TestInlinePhotoURL(t *testing.T) {
	text, parseMode, _ := inlineTestCaption()
	p := &InlinePhotoURL{PhotoURL: "https://e.com/p.jpg", PhotoWidth: 640, PhotoHeight: 480, Text: text, ParseMode: parseMode}
	res, err := p.TL()
	if err != nil {
		t.Fatalf("TL() error: %v", err)
	}
	r, ok := res.(*tg.InputBotInlineResult)
	if !ok {
		t.Fatalf("result type = %T", res)
	}
	if len(r.ID) != 36 || strings.Count(r.ID, "-") != 4 {
		t.Fatalf("an empty ID must get a random UUID, got %q", r.ID)
	}
	if r.Type != "photo" {
		t.Fatalf("type = %q, want photo", r.Type)
	}
	if r.Content.URL != p.PhotoURL || r.Content.MimeType != "image/jpeg" {
		t.Fatalf("content = %+v", r.Content)
	}
	size, ok := r.Content.Attributes[0].(*tg.DocumentAttributeImageSize)
	if !ok || size.W != 640 || size.H != 480 {
		t.Fatalf("content attributes = %+v, want the photo size", r.Content.Attributes)
	}
	// Without a thumbnail the photo stands in for it.
	if r.Thumb != r.Content {
		t.Fatalf("thumb = %+v, want the photo", r.Thumb)
	}
	msg, ok := r.SendMessage.(*tg.InputBotInlineMessageMediaAuto)
	if !ok || msg.Message != "bold plain" || len(msg.Entities) != 1 {
		t.Fatalf("send_message = %+v", r.SendMessage)
	}
	r.SetFlags()
	if r.Flags.Has(1) || r.Flags.Has(2) || !r.Flags.Has(4) || !r.Flags.Has(5) {
		t.Fatalf("flags = %032b, want thumb and content only", r.Flags)
	}

	p = &InlinePhotoURL{ID: "fixed", PhotoURL: "https://e.com/p.jpg", ThumbURL: "https://e.com/t.jpg", Title: "T", Description: "D"}
	res, err = p.TL()
	if err != nil {
		t.Fatalf("TL() error: %v", err)
	}
	r = res.(*tg.InputBotInlineResult)
	if r.ID != "fixed" || r.Title != "T" || r.Description != "D" {
		t.Fatalf("result = id %q title %q description %q", r.ID, r.Title, r.Description)
	}
	if r.Thumb.URL != "https://e.com/t.jpg" || len(r.Thumb.Attributes) != 0 {
		t.Fatalf("thumb = %+v, want a bare JPEG thumbnail", r.Thumb)
	}
	if r.Content.Attributes[0].(*tg.DocumentAttributeImageSize).W != 0 {
		t.Fatalf("an unknown photo size must still be sent as a zero size")
	}

	if _, err := (&InlinePhotoURL{}).TL(); err == nil || !strings.Contains(err.Error(), "photo URL is empty") {
		t.Fatalf("empty photo URL error = %v", err)
	}
}

func TestInlineGifAndMpeg4Results(t *testing.T) {
	gif, err := (&InlineGifURL{ID: "g", GIFURL: "https://e.com/a.gif", ThumbURL: "https://e.com/a.webp", ThumbMIME: "image/webp"}).TL()
	if err != nil {
		t.Fatalf("InlineGifURL error: %v", err)
	}
	g := gif.(*tg.InputBotInlineResult)
	if g.Type != "gif" || g.Content.MimeType != "image/gif" || len(g.Content.Attributes) != 0 {
		t.Fatalf("gif = type %q content %+v", g.Type, g.Content)
	}
	if g.Thumb.MimeType != "image/webp" {
		t.Fatalf("thumb mime = %q, want the given one", g.Thumb.MimeType)
	}

	mpeg4, err := (&InlineMpeg4GifURL{
		ID: "m", MPEG4URL: "https://e.com/a.mp4", ThumbURL: "https://e.com/a.jpg",
		MPEG4Width: 320, MPEG4Height: 200, MPEG4Duration: 3.5, Text: "cap", InvertMedia: true,
	}).TL()
	if err != nil {
		t.Fatalf("InlineMpeg4GifURL error: %v", err)
	}
	m := mpeg4.(*tg.InputBotInlineResult)
	if m.Type != "gif" || m.Content.MimeType != "video/mp4" {
		t.Fatalf("mpeg4 = type %q mime %q", m.Type, m.Content.MimeType)
	}
	video := m.Content.Attributes[0].(*tg.DocumentAttributeVideo)
	if video.W != 320 || video.H != 200 || video.Duration != 3.5 {
		t.Fatalf("video attributes = %+v", video)
	}
	if m.Thumb.MimeType != "image/jpeg" {
		t.Fatalf("thumb mime = %q, want the JPEG default", m.Thumb.MimeType)
	}
	if msg := m.SendMessage.(*tg.InputBotInlineMessageMediaAuto); !msg.InvertMedia {
		t.Fatalf("invert_media must follow InvertMedia")
	}

	// A size needs both dimensions.
	gif, _ = (&InlineGifURL{GIFURL: "https://e.com/a.gif", ThumbURL: "https://e.com/a.jpg", GIFWidth: 100}).TL()
	if len(gif.(*tg.InputBotInlineResult).Content.Attributes) != 0 {
		t.Fatalf("a width without a height must not produce a size attribute")
	}
	for _, b := range []InlineResultBuilder{
		&InlineGifURL{ThumbURL: "https://e.com/a.jpg"},
		&InlineMpeg4GifURL{MPEG4URL: "https://e.com/a.mp4"},
	} {
		if _, err := b.TL(); err == nil {
			t.Fatalf("%T: a missing URL must be an error", b)
		}
	}
}

func TestInlineMediaURLResults(t *testing.T) {
	video, err := (&InlineVideoURL{
		ID: "v", VideoURL: "https://e.com/a.mov", ThumbURL: "https://e.com/a.jpg", Title: "Clip",
		VideoWidth: 1280, VideoHeight: 720, VideoDuration: 12, Description: "d",
	}).TL()
	if err != nil {
		t.Fatalf("InlineVideoURL error: %v", err)
	}
	v := video.(*tg.InputBotInlineResult)
	if v.Type != "video" || v.Title != "Clip" || v.Description != "d" {
		t.Fatalf("video = type %q title %q description %q", v.Type, v.Title, v.Description)
	}
	if v.Content.MimeType != "video/mp4" || v.Thumb.MimeType != "image/jpeg" {
		t.Fatalf("video mimes: content %q thumb %q", v.Content.MimeType, v.Thumb.MimeType)
	}
	if attr := v.Content.Attributes[0].(*tg.DocumentAttributeVideo); attr.W != 1280 || attr.Duration != 12 {
		t.Fatalf("video attributes = %+v", attr)
	}

	audio, err := (&InlineAudioURL{ID: "a", AudioURL: "https://e.com/a.mp3", Title: "Song", Performer: "Band", AudioDuration: 180}).TL()
	if err != nil {
		t.Fatalf("InlineAudioURL error: %v", err)
	}
	a := audio.(*tg.InputBotInlineResult)
	attr, ok := a.Content.Attributes[0].(*tg.DocumentAttributeAudio)
	if a.Type != "audio" || !ok || attr.Title != "Song" || attr.Performer != "Band" || attr.Duration != 180 || attr.Voice {
		t.Fatalf("audio = type %q attributes %+v", a.Type, a.Content.Attributes)
	}
	if a.Content.MimeType != "audio/mpeg" || a.Thumb != nil {
		t.Fatalf("audio content = %+v thumb = %+v", a.Content, a.Thumb)
	}

	voice, err := (&InlineVoiceURL{ID: "o", VoiceURL: "https://e.com/v.mp3", Title: "Note", VoiceDuration: 9}).TL()
	if err != nil {
		t.Fatalf("InlineVoiceURL error: %v", err)
	}
	o := voice.(*tg.InputBotInlineResult)
	if attr := o.Content.Attributes[0].(*tg.DocumentAttributeAudio); o.Type != "voice" || attr.Title != "Note" || attr.Duration != 9 || attr.Performer != "" {
		t.Fatalf("voice = type %q attributes %+v", o.Type, o.Content.Attributes)
	}

	anim, err := (&InlineAnimationURL{AnimationURL: "https://e.com/a.mp4", AnimationWidth: 400, AnimationHeight: 300, AnimationDuration: 2}).TL()
	if err != nil {
		t.Fatalf("InlineAnimationURL error: %v", err)
	}
	an := anim.(*tg.InputBotInlineResult)
	if an.Type != "gif" || an.Content.MimeType != "image/gif" {
		t.Fatalf("animation = type %q mime %q", an.Type, an.Content.MimeType)
	}
	if an.Thumb != an.Content {
		t.Fatalf("thumb = %+v, want the animation", an.Thumb)
	}
	anim, _ = (&InlineAnimationURL{AnimationURL: "https://e.com/a.mp4", ThumbURL: "https://e.com/a.png", ThumbMIME: "image/png"}).TL()
	if thumb := anim.(*tg.InputBotInlineResult).Thumb; thumb.MimeType != "image/png" {
		t.Fatalf("thumb mime = %q, want the given one", thumb.MimeType)
	}

	doc, err := (&InlineDocumentURL{DocumentURL: "https://e.com/a.pdf", Title: "Paper", ThumbURL: "https://e.com/a.jpg", ThumbWidth: 100, ThumbHeight: 50}).TL()
	if err != nil {
		t.Fatalf("InlineDocumentURL error: %v", err)
	}
	d := doc.(*tg.InputBotInlineResult)
	if d.Type != "file" || d.Content.MimeType != "application/zip" || len(d.Content.Attributes) != 0 {
		t.Fatalf("document = type %q content %+v", d.Type, d.Content)
	}
	if size := d.Thumb.Attributes[0].(*tg.DocumentAttributeImageSize); size.W != 100 || size.H != 50 {
		t.Fatalf("thumb attributes = %+v", d.Thumb.Attributes)
	}
	doc, _ = (&InlineDocumentURL{DocumentURL: "https://e.com/a.pdf", MIME: "application/pdf"}).TL()
	d = doc.(*tg.InputBotInlineResult)
	if d.Content.MimeType != "application/pdf" || d.Thumb != nil {
		t.Fatalf("document = content %+v thumb %+v", d.Content, d.Thumb)
	}
}

func TestInlineCachedResults(t *testing.T) {
	photoID := inlineTestFileID(t, fileid.FileTypePhoto, 11, 12)
	docID := inlineTestFileID(t, fileid.FileTypeDocument, 21, 22)
	text, parseMode, _ := inlineTestCaption()

	photo, err := (&InlineCachedPhoto{PhotoFileID: photoID, Title: "P", Description: "d", Text: text, ParseMode: parseMode}).TL()
	if err != nil {
		t.Fatalf("InlineCachedPhoto error: %v", err)
	}
	p, ok := photo.(*tg.InputBotInlineResultPhoto)
	if !ok || p.Type != "photo" {
		t.Fatalf("cached photo = %+v", photo)
	}
	if input, ok := p.Photo.(*tg.InputPhoto); !ok || input.ID != 11 || input.AccessHash != 12 || string(input.FileReference) != "ref" {
		t.Fatalf("cached photo input = %+v", p.Photo)
	}
	if msg := p.SendMessage.(*tg.InputBotInlineMessageMediaAuto); msg.Message != "bold plain" {
		t.Fatalf("caption = %q", msg.Message)
	}

	tests := []struct {
		name        string
		builder     InlineResultBuilder
		kind        string
		title, desc string
		invert      bool
		caption     string
	}{
		{"gif", &InlineCachedGif{GIFFileID: docID, Title: "G", Text: "c", InvertMedia: true}, "gif", "G", "", true, "c"},
		{"mpeg4 gif", &InlineCachedMpeg4Gif{MPEG4FileID: docID}, "gif", "", "", false, ""},
		{"animation", &InlineCachedAnimation{AnimationFileID: docID, Title: "A"}, "gif", "A", "", false, ""},
		{"video", &InlineCachedVideo{VideoFileID: docID, Title: "V", Description: "d"}, "video", "V", "d", false, ""},
		{"audio", &InlineCachedAudio{AudioFileID: docID}, "audio", "", "", false, ""},
		{"voice", &InlineCachedVoice{VoiceFileID: docID, Title: "N"}, "voice", "N", "", false, ""},
		{"document", &InlineCachedDocument{DocumentFileID: docID, Title: "D", Description: "d"}, "file", "D", "d", false, ""},
		{"sticker", &InlineCachedSticker{StickerFileID: docID}, "sticker", "", "", false, ""},
	}
	for _, tc := range tests {
		res, err := tc.builder.TL()
		if err != nil {
			t.Fatalf("%s: TL() error: %v", tc.name, err)
		}
		d, ok := res.(*tg.InputBotInlineResultDocument)
		if !ok {
			t.Fatalf("%s: result type = %T", tc.name, res)
		}
		if d.Type != tc.kind || d.Title != tc.title || d.Description != tc.desc {
			t.Fatalf("%s: type %q title %q description %q", tc.name, d.Type, d.Title, d.Description)
		}
		if input, ok := d.Document.(*tg.InputDocument); !ok || input.ID != 21 || input.AccessHash != 22 {
			t.Fatalf("%s: document = %+v", tc.name, d.Document)
		}
		msg, ok := d.SendMessage.(*tg.InputBotInlineMessageMediaAuto)
		if !ok || msg.Message != tc.caption || msg.InvertMedia != tc.invert {
			t.Fatalf("%s: send_message = %+v", tc.name, d.SendMessage)
		}
	}

	if _, err := (&InlineCachedGif{GIFFileID: "not-a-file-id"}).TL(); err == nil {
		t.Fatal("an invalid file id must be an error")
	}
	if _, err := (&InlineCachedPhoto{}).TL(); err == nil {
		t.Fatal("an empty file id must be an error")
	}
}

func TestInlineContentReplacesCaption(t *testing.T) {
	content := &InputTextMessageContent{Text: "hi", DisablePreview: true}
	markup := &tg.ReplyInlineMarkup{}
	// Every builder gets the same content override and reply markup.
	setContent := func(b InlineResultBuilder) {
		switch v := b.(type) {
		case *InlinePhotoURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineGifURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineVideoURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineAudioURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineVoiceURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineAnimationURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineDocumentURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineMpeg4GifURL:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedPhoto:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedGif:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedMpeg4Gif:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedAnimation:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedVideo:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedAudio:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedVoice:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedDocument:
			v.Content, v.ReplyMarkup = content, markup
		case *InlineCachedSticker:
			v.Content, v.ReplyMarkup = content, markup
		}
	}
	builders := []InlineResultBuilder{
		&InlinePhotoURL{PhotoURL: "https://e.com/p.jpg", Text: "ignored"},
		&InlineGifURL{GIFURL: "https://e.com/a.gif", ThumbURL: "https://e.com/a.jpg"},
		&InlineMpeg4GifURL{MPEG4URL: "https://e.com/a.mp4", ThumbURL: "https://e.com/a.jpg"},
		&InlineVideoURL{VideoURL: "https://e.com/a.mp4", ThumbURL: "https://e.com/a.jpg", Title: "v"},
		&InlineAudioURL{AudioURL: "https://e.com/a.mp3", Title: "a"},
		&InlineVoiceURL{VoiceURL: "https://e.com/a.mp3", Title: "o"},
		&InlineAnimationURL{AnimationURL: "https://e.com/a.mp4"},
		&InlineDocumentURL{DocumentURL: "https://e.com/a.zip", Title: "d"},
		&InlineCachedPhoto{PhotoFileID: inlineTestFileID(t, fileid.FileTypePhoto, 1, 2), Text: "ignored"},
		&InlineCachedGif{GIFFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2)},
		&InlineCachedMpeg4Gif{MPEG4FileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2)},
		&InlineCachedAnimation{AnimationFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2)},
		&InlineCachedVideo{VideoFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2), Title: "v"},
		&InlineCachedAudio{AudioFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2)},
		&InlineCachedVoice{VoiceFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2), Title: "o"},
		&InlineCachedDocument{DocumentFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2), Title: "d"},
		&InlineCachedSticker{StickerFileID: inlineTestFileID(t, fileid.FileTypeDocument, 1, 2)},
	}
	for _, b := range builders {
		setContent(b)
		res, err := b.TL()
		if err != nil {
			t.Fatalf("%T: TL() error: %v", b, err)
		}
		var send tg.InputBotInlineMessageClass
		switch r := res.(type) {
		case *tg.InputBotInlineResult:
			send = r.SendMessage
		case *tg.InputBotInlineResultPhoto:
			send = r.SendMessage
		case *tg.InputBotInlineResultDocument:
			send = r.SendMessage
		}
		msg, ok := send.(*tg.InputBotInlineMessageText)
		if !ok || msg.Message != "hi" || !msg.NoWebpage || msg.ReplyMarkup != markup {
			t.Fatalf("%T: send_message = %+v, want the content override", b, send)
		}
	}
}

func TestInlineMessageContents(t *testing.T) {
	markup := &tg.ReplyInlineMarkup{}

	if _, err := (&InputMessageContent{Type: "nope"}).InlineMessageTL(markup); err == nil {
		t.Fatal("an unknown content type must be an error")
	}
	if _, err := (&InputMessageContent{Type: InputContentInvoice}).InlineMessageTL(markup); err == nil {
		t.Fatal("an invoice is not a message an inline result can send")
	}

	text, err := (&InputTextMessageContent{Text: "plain", DisablePreview: true}).InlineMessageTL(markup)
	if err != nil {
		t.Fatalf("text content: %v", err)
	}
	if msg := text.(*tg.InputBotInlineMessageText); msg.Message != "plain" || !msg.NoWebpage || msg.ReplyMarkup != markup {
		t.Fatalf("text message = %+v", msg)
	}
	text, _ = (&InputTextMessageContent{Text: "<i>x</i>", ParseMode: params.ParseModeHTML}).InlineMessageTL(nil)
	if msg := text.(*tg.InputBotInlineMessageText); msg.Message != "x" || len(msg.Entities) != 1 {
		t.Fatalf("parsed text message = %+v", msg)
	}
	text, _ = (&InputTextMessageContent{Text: "x", Entities: []tg.MessageEntityClass{&tg.MessageEntityBold{Length: 1}}}).InlineMessageTL(nil)
	if msg := text.(*tg.InputBotInlineMessageText); msg.Message != "x" || len(msg.Entities) != 1 {
		t.Fatalf("message with given entities = %+v", msg)
	}
	if _, err := (&InputTextMessageContent{Text: "x", ParseMode: "bogus"}).InlineMessageTL(nil); err == nil {
		t.Fatal("an unknown parse mode must be an error")
	}

	geo, err := (&InputLocationMessageContent{Latitude: 1.5, Longitude: 2.5, HorizontalAccuracy: 30, Heading: 90, Period: 60, ProximityRadius: 100}).InlineMessageTL(markup)
	if err != nil {
		t.Fatalf("location content: %v", err)
	}
	g := geo.(*tg.InputBotInlineMessageMediaGeo)
	if g.GeoPoint.(*tg.InputGeoPoint).AccuracyRadius != 30 || g.Heading != 90 || g.Period != 60 || g.ProximityNotificationRadius != 100 || g.ReplyMarkup != markup {
		t.Fatalf("geo message = %+v", g)
	}

	venue, _ := (&InputVenueMessageContent{Latitude: 1, Longitude: 2, Title: "Cafe", Address: "1 St", VenueID: "v", VenueType: "t"}).InlineMessageTL(nil)
	if v := venue.(*tg.InputBotInlineMessageMediaVenue); v.Title != "Cafe" || v.Address != "1 St" || v.VenueID != "v" || v.VenueType != "t" || v.Provider != "" {
		t.Fatalf("venue message = %+v", v)
	}

	contact, _ := (&InputContactMessageContent{PhoneNumber: "+15550100", FirstName: "Ada", LastName: "L", VCard: "vc"}).InlineMessageTL(nil)
	if c := contact.(*tg.InputBotInlineMessageMediaContact); c.PhoneNumber != "+15550100" || c.FirstName != "Ada" || c.LastName != "L" || c.Vcard != "vc" {
		t.Fatalf("contact message = %+v", c)
	}

	// The tagged form builds the content of its Type.
	tagged, err := (&InputMessageContent{
		Type: InputContentLocation, Latitude: 1.5, Longitude: 2.5, HorizontalAccuracy: 30, Period: 60,
	}).InlineMessageTL(nil)
	if err != nil {
		t.Fatalf("tagged content: %v", err)
	}
	if g := tagged.(*tg.InputBotInlineMessageMediaGeo); g.Period != 60 || g.GeoPoint.(*tg.InputGeoPoint).AccuracyRadius != 30 {
		t.Fatalf("tagged location = %+v", g)
	}
	tagged, _ = (&InputMessageContent{Type: InputContentVenue, Latitude: 1, Longitude: 2, Title: "Cafe", VenueType: "t"}).InlineMessageTL(nil)
	if v := tagged.(*tg.InputBotInlineMessageMediaVenue); v.Title != "Cafe" || v.VenueType != "t" {
		t.Fatalf("tagged venue = %+v", v)
	}
	tagged, _ = (&InputMessageContent{Type: InputContentText, Text: "hi", DisablePreview: true}).InlineMessageTL(nil)
	if m := tagged.(*tg.InputBotInlineMessageText); m.Message != "hi" || !m.NoWebpage {
		t.Fatalf("tagged text = %+v", m)
	}
	tagged, _ = (&InputMessageContent{Type: InputContentContact, PhoneNumber: "+1", FirstName: "Ada"}).InlineMessageTL(nil)
	if c := tagged.(*tg.InputBotInlineMessageMediaContact); c.FirstName != "Ada" {
		t.Fatalf("tagged contact = %+v", c)
	}
}
