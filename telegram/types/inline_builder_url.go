package types

import (
	"crypto/rand"
	"fmt"

	"github.com/mtgo-labs/mtgo/telegram/fileid"
	"github.com/mtgo-labs/mtgo/tg"
)

// The builders in this file complete the InlineResultBuilder set: results
// whose media the Telegram servers download from a URL, and results that
// reference a file the bot has already seen by its file_id. An empty ID gets
// a random identifier, and Content replaces the caption message when set.

// inlineContent is the message half shared by the URL and cached results: a
// caption parsed with ParseMode, or a content that replaces it.
type inlineContent struct {
	Text        string
	ParseMode   ParseMode
	Entities    []tg.MessageEntityClass
	InvertMedia bool
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// message builds the message the result sends.
func (c inlineContent) message() (tg.InputBotInlineMessageClass, error) {
	if c.Content != nil {
		return c.Content.InlineMessageTL(c.ReplyMarkup)
	}
	text, entities, err := inlineParseText(c.ParseMode, c.Text, c.Entities)
	if err != nil {
		return nil, err
	}
	return &tg.InputBotInlineMessageMediaAuto{
		InvertMedia: c.InvertMedia,
		Message:     text,
		Entities:    entities,
		ReplyMarkup: c.ReplyMarkup,
	}, nil
}

// webDocument is a document addressed by a URL whose size is unknown.
func webDocument(url, mimeType string, attributes ...tg.DocumentAttributeClass) *tg.InputWebDocument {
	return &tg.InputWebDocument{URL: url, MimeType: mimeType, Attributes: attributes}
}

// imageSize is the image size attribute of a photo.
func imageSize(w, h int32) []tg.DocumentAttributeClass {
	return []tg.DocumentAttributeClass{&tg.DocumentAttributeImageSize{W: w, H: h}}
}

// inlineResultID returns id, or a fresh random identifier when id is empty.
func inlineResultID(id string) (string, error) {
	if id != "" {
		return id, nil
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate inline result id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// inlineDocument resolves a file_id into the input document it names.
func inlineDocument(fileID string) (*tg.InputDocument, error) {
	file, err := fileid.Decode(fileID)
	if err != nil {
		return nil, err
	}
	return &tg.InputDocument{ID: file.ID, AccessHash: file.AccessHash, FileReference: file.FileReference}, nil
}

// InlinePhotoURL builds an inline photo result from a URL the Telegram
// servers download the photo from.
//
// Example:
//
//	result, err := (&types.InlinePhotoURL{
//	    PhotoURL: "https://example.com/cat.jpg", PhotoWidth: 640, PhotoHeight: 480,
//	}).TL()
type InlinePhotoURL struct {
	// PhotoURL is the URL of the photo; PhotoWidth and PhotoHeight are its
	// dimensions.
	PhotoURL    string
	PhotoWidth  int32
	PhotoHeight int32
	// ThumbURL is the URL of the thumbnail shown in the result list. The
	// photo itself stands in for it when empty.
	ThumbURL string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID          string
	Title       string
	Description string
	Text        string
	ParseMode   ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (p *InlinePhotoURL) TL() (tg.InputBotInlineResultClass, error) {
	if p.PhotoURL == "" {
		return nil, fmt.Errorf("inline photo result %q: photo URL is empty", p.ID)
	}
	id, err := inlineResultID(p.ID)
	if err != nil {
		return nil, err
	}
	photo := webDocument(p.PhotoURL, "image/jpeg", imageSize(p.PhotoWidth, p.PhotoHeight)...)
	thumb := photo
	if p.ThumbURL != "" {
		thumb = webDocument(p.ThumbURL, "image/jpeg")
	}
	send, err := p.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline photo result %q: %w", p.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "photo",
		Title:       p.Title,
		Description: p.Description,
		Thumb:       thumb,
		Content:     photo,
		SendMessage: send,
	}, nil
}

func (p *InlinePhotoURL) content() inlineContent {
	return inlineContent{Text: p.Text, ParseMode: p.ParseMode, Entities: p.Entities, Content: p.Content, ReplyMarkup: p.ReplyMarkup}
}

// InlineGifURL builds an inline GIF result from a URL the Telegram servers
// download the GIF from, with a mandatory thumbnail URL.
//
// Example:
//
//	result, err := (&types.InlineGifURL{GIFURL: "https://example.com/a.gif", ThumbURL: "https://example.com/a.jpg"}).TL()
type InlineGifURL struct {
	// GIFURL is the URL of the GIF; GIFWidth and GIFHeight are its dimensions
	// and GIFDuration its duration in seconds.
	GIFURL      string
	GIFWidth    int32
	GIFHeight   int32
	GIFDuration float64
	// ThumbURL is the URL of the thumbnail shown in the result list.
	ThumbURL string
	// ThumbMIME is the MIME type of the thumbnail, image/jpeg when empty.
	ThumbMIME string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Title     string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// InvertMedia shows the caption above the GIF.
	InvertMedia bool
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (g *InlineGifURL) TL() (tg.InputBotInlineResultClass, error) {
	if g.GIFURL == "" || g.ThumbURL == "" {
		return nil, fmt.Errorf("inline gif result %q: gif URL and thumbnail URL are required", g.ID)
	}
	id, err := inlineResultID(g.ID)
	if err != nil {
		return nil, err
	}
	gif := webDocument(g.GIFURL, "image/gif")
	if g.GIFWidth > 0 && g.GIFHeight > 0 {
		gif.Attributes = imageSize(g.GIFWidth, g.GIFHeight)
	}
	thumbMIME := g.ThumbMIME
	if thumbMIME == "" {
		thumbMIME = "image/jpeg"
	}
	send, err := g.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline gif result %q: %w", g.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "gif",
		Title:       g.Title,
		Content:     gif,
		Thumb:       webDocument(g.ThumbURL, thumbMIME),
		SendMessage: send,
	}, nil
}

func (g *InlineGifURL) content() inlineContent {
	return inlineContent{Text: g.Text, ParseMode: g.ParseMode, Entities: g.Entities, InvertMedia: g.InvertMedia, Content: g.Content, ReplyMarkup: g.ReplyMarkup}
}

// InlineMpeg4GifURL builds an inline MP4 video result shown as a GIF, from a
// URL the Telegram servers download the video from, with a mandatory
// thumbnail URL.
//
// Example:
//
//	result, err := (&types.InlineMpeg4GifURL{MPEG4URL: "https://example.com/a.mp4", ThumbURL: "https://example.com/a.jpg"}).TL()
type InlineMpeg4GifURL struct {
	// MPEG4URL is the URL of the video; MPEG4Width and MPEG4Height are its
	// dimensions and MPEG4Duration its duration in seconds.
	MPEG4URL      string
	MPEG4Width    int32
	MPEG4Height   int32
	MPEG4Duration float64
	// ThumbURL is the URL of the thumbnail shown in the result list.
	ThumbURL string
	// ThumbMIME is the MIME type of the thumbnail, image/jpeg when empty.
	ThumbMIME string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Title     string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// InvertMedia shows the caption above the video.
	InvertMedia bool
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (g *InlineMpeg4GifURL) TL() (tg.InputBotInlineResultClass, error) {
	if g.MPEG4URL == "" || g.ThumbURL == "" {
		return nil, fmt.Errorf("inline mpeg4 gif result %q: video URL and thumbnail URL are required", g.ID)
	}
	id, err := inlineResultID(g.ID)
	if err != nil {
		return nil, err
	}
	video := webDocument(g.MPEG4URL, "video/mp4")
	if g.MPEG4Width > 0 && g.MPEG4Height > 0 {
		video.Attributes = videoSize(g.MPEG4Width, g.MPEG4Height, g.MPEG4Duration)
	}
	thumbMIME := g.ThumbMIME
	if thumbMIME == "" {
		thumbMIME = "image/jpeg"
	}
	send, err := g.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline mpeg4 gif result %q: %w", g.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "gif",
		Title:       g.Title,
		Content:     video,
		Thumb:       webDocument(g.ThumbURL, thumbMIME),
		SendMessage: send,
	}, nil
}

func (g *InlineMpeg4GifURL) content() inlineContent {
	return inlineContent{Text: g.Text, ParseMode: g.ParseMode, Entities: g.Entities, InvertMedia: g.InvertMedia, Content: g.Content, ReplyMarkup: g.ReplyMarkup}
}

// videoSize is the video attribute carrying the dimensions and the duration.
func videoSize(w, h int32, duration float64) []tg.DocumentAttributeClass {
	return []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{W: w, H: h, Duration: duration}}
}

// InlineVideoURL builds an inline video result from a URL the Telegram
// servers download the video from, with a mandatory thumbnail URL.
//
// Example:
//
//	result, err := (&types.InlineVideoURL{
//	    VideoURL: "https://example.com/a.mp4", ThumbURL: "https://example.com/a.jpg", Title: "Demo",
//	}).TL()
type InlineVideoURL struct {
	// VideoURL is the URL of the video.
	VideoURL string
	// ThumbURL is the URL of the thumbnail shown in the result list.
	ThumbURL string
	Title    string
	// MIME is the MIME type of the video, video/mp4 when empty.
	MIME string
	// VideoWidth and VideoHeight are the dimensions of the video and
	// VideoDuration its duration in seconds.
	VideoWidth    int32
	VideoHeight   int32
	VideoDuration float64
	Description   string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (v *InlineVideoURL) TL() (tg.InputBotInlineResultClass, error) {
	if v.VideoURL == "" || v.ThumbURL == "" {
		return nil, fmt.Errorf("inline video result %q: video URL and thumbnail URL are required", v.ID)
	}
	id, err := inlineResultID(v.ID)
	if err != nil {
		return nil, err
	}
	mimeType := v.MIME
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	video := webDocument(v.VideoURL, mimeType, videoSize(v.VideoWidth, v.VideoHeight, v.VideoDuration)...)
	send, err := v.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline video result %q: %w", v.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "video",
		Title:       v.Title,
		Description: v.Description,
		Thumb:       webDocument(v.ThumbURL, "image/jpeg"),
		Content:     video,
		SendMessage: send,
	}, nil
}

func (v *InlineVideoURL) content() inlineContent {
	return inlineContent{Text: v.Text, ParseMode: v.ParseMode, Entities: v.Entities, Content: v.Content, ReplyMarkup: v.ReplyMarkup}
}

// InlineAudioURL builds an inline audio result from a URL the Telegram
// servers download the track from.
//
// Example:
//
//	result, err := (&types.InlineAudioURL{AudioURL: "https://example.com/a.mp3", Title: "Song", Performer: "Band"}).TL()
type InlineAudioURL struct {
	// AudioURL is the URL of the MP3 track and Title its name; Performer is
	// the artist and AudioDuration the length in whole seconds.
	AudioURL      string
	Title         string
	Performer     string
	AudioDuration int32
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (a *InlineAudioURL) TL() (tg.InputBotInlineResultClass, error) {
	if a.AudioURL == "" {
		return nil, fmt.Errorf("inline audio result %q: audio URL is empty", a.ID)
	}
	id, err := inlineResultID(a.ID)
	if err != nil {
		return nil, err
	}
	audio := webDocument(a.AudioURL, "audio/mpeg", &tg.DocumentAttributeAudio{
		Duration:  a.AudioDuration,
		Title:     a.Title,
		Performer: a.Performer,
	})
	send, err := a.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline audio result %q: %w", a.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "audio",
		Title:       a.Title,
		Content:     audio,
		SendMessage: send,
	}, nil
}

func (a *InlineAudioURL) content() inlineContent {
	return inlineContent{Text: a.Text, ParseMode: a.ParseMode, Entities: a.Entities, Content: a.Content, ReplyMarkup: a.ReplyMarkup}
}

// InlineVoiceURL builds an inline voice message result from a URL the
// Telegram servers download the recording from.
//
// Example:
//
//	result, err := (&types.InlineVoiceURL{VoiceURL: "https://example.com/a.mp3", Title: "Note"}).TL()
type InlineVoiceURL struct {
	// VoiceURL is the URL of the MP3 recording and Title its name;
	// VoiceDuration is the length in whole seconds.
	VoiceURL      string
	Title         string
	VoiceDuration int32
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (v *InlineVoiceURL) TL() (tg.InputBotInlineResultClass, error) {
	if v.VoiceURL == "" {
		return nil, fmt.Errorf("inline voice result %q: voice URL is empty", v.ID)
	}
	id, err := inlineResultID(v.ID)
	if err != nil {
		return nil, err
	}
	voice := webDocument(v.VoiceURL, "audio/mpeg", &tg.DocumentAttributeAudio{
		Duration: v.VoiceDuration,
		Title:    v.Title,
	})
	send, err := v.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline voice result %q: %w", v.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "voice",
		Title:       v.Title,
		Content:     voice,
		SendMessage: send,
	}, nil
}

func (v *InlineVoiceURL) content() inlineContent {
	return inlineContent{Text: v.Text, ParseMode: v.ParseMode, Entities: v.Entities, Content: v.Content, ReplyMarkup: v.ReplyMarkup}
}

// InlineAnimationURL builds an inline GIF result from a URL the Telegram
// servers download the animation from. Unlike InlineGifURL the thumbnail URL
// is optional: the animation stands in for it.
//
// Example:
//
//	result, err := (&types.InlineAnimationURL{AnimationURL: "https://example.com/a.mp4"}).TL()
type InlineAnimationURL struct {
	// AnimationURL is the URL of the animation; AnimationWidth and
	// AnimationHeight are its dimensions and AnimationDuration its length in
	// seconds.
	AnimationURL      string
	AnimationWidth    int32
	AnimationHeight   int32
	AnimationDuration float64
	// ThumbURL is the URL of the thumbnail shown in the result list.
	ThumbURL string
	// ThumbMIME is the MIME type of the thumbnail, image/jpeg when empty.
	ThumbMIME string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID          string
	Title       string
	Description string
	Text        string
	ParseMode   ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (a *InlineAnimationURL) TL() (tg.InputBotInlineResultClass, error) {
	if a.AnimationURL == "" {
		return nil, fmt.Errorf("inline animation result %q: animation URL is empty", a.ID)
	}
	id, err := inlineResultID(a.ID)
	if err != nil {
		return nil, err
	}
	animation := webDocument(a.AnimationURL, "image/gif", videoSize(a.AnimationWidth, a.AnimationHeight, a.AnimationDuration)...)
	thumb := animation
	if a.ThumbURL != "" {
		thumbMIME := a.ThumbMIME
		if thumbMIME == "" {
			thumbMIME = "image/jpeg"
		}
		thumb = webDocument(a.ThumbURL, thumbMIME)
	}
	send, err := a.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline animation result %q: %w", a.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "gif",
		Title:       a.Title,
		Description: a.Description,
		Thumb:       thumb,
		Content:     animation,
		SendMessage: send,
	}, nil
}

func (a *InlineAnimationURL) content() inlineContent {
	return inlineContent{Text: a.Text, ParseMode: a.ParseMode, Entities: a.Entities, Content: a.Content, ReplyMarkup: a.ReplyMarkup}
}

// InlineDocumentURL builds an inline file result from a URL the Telegram
// servers download the file from.
//
// Example:
//
//	result, err := (&types.InlineDocumentURL{
//	    DocumentURL: "https://example.com/a.zip", Title: "Archive", ThumbURL: "https://example.com/a.jpg",
//	}).TL()
type InlineDocumentURL struct {
	// DocumentURL is the URL of the file.
	DocumentURL string
	Title       string
	// MIME is the MIME type of the file, application/zip when empty.
	MIME        string
	Description string
	// ThumbURL is the URL of the thumbnail shown in the result list; ThumbURL
	// together with ThumbWidth and ThumbHeight describe it.
	ThumbURL    string
	ThumbWidth  int32
	ThumbHeight int32
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (d *InlineDocumentURL) TL() (tg.InputBotInlineResultClass, error) {
	if d.DocumentURL == "" {
		return nil, fmt.Errorf("inline document result %q: document URL is empty", d.ID)
	}
	id, err := inlineResultID(d.ID)
	if err != nil {
		return nil, err
	}
	mimeType := d.MIME
	if mimeType == "" {
		mimeType = "application/zip"
	}
	var thumb *tg.InputWebDocument
	if d.ThumbURL != "" {
		thumb = webDocument(d.ThumbURL, "image/jpeg", imageSize(d.ThumbWidth, d.ThumbHeight)...)
	}
	send, err := d.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline document result %q: %w", d.ID, err)
	}
	return &tg.InputBotInlineResult{
		ID:          id,
		Type:        "file",
		Title:       d.Title,
		Description: d.Description,
		Thumb:       thumb,
		Content:     webDocument(d.DocumentURL, mimeType),
		SendMessage: send,
	}, nil
}

func (d *InlineDocumentURL) content() inlineContent {
	return inlineContent{Text: d.Text, ParseMode: d.ParseMode, Entities: d.Entities, Content: d.Content, ReplyMarkup: d.ReplyMarkup}
}

// InlineCachedPhoto builds an inline photo result referencing a photo the
// bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedPhoto{PhotoFileID: fileID}).TL()
type InlineCachedPhoto struct {
	// PhotoFileID is the file_id of the photo.
	PhotoFileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID          string
	Title       string
	Description string
	Text        string
	ParseMode   ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (p *InlineCachedPhoto) TL() (tg.InputBotInlineResultClass, error) {
	if p.PhotoFileID == "" {
		return nil, fmt.Errorf("inline photo result %q: photo file id is empty", p.ID)
	}
	id, err := inlineResultID(p.ID)
	if err != nil {
		return nil, err
	}
	file, err := fileid.Decode(p.PhotoFileID)
	if err != nil {
		return nil, fmt.Errorf("inline photo result %q: decode photo file id: %w", p.ID, err)
	}
	send, err := p.content().message()
	if err != nil {
		return nil, fmt.Errorf("inline photo result %q: %w", p.ID, err)
	}
	return &tg.InputBotInlineResultPhoto{
		ID:   id,
		Type: "photo",
		Photo: &tg.InputPhoto{
			ID:            file.ID,
			AccessHash:    file.AccessHash,
			FileReference: file.FileReference,
		},
		SendMessage: send,
	}, nil
}

func (p *InlineCachedPhoto) content() inlineContent {
	return inlineContent{Text: p.Text, ParseMode: p.ParseMode, Entities: p.Entities, Content: p.Content, ReplyMarkup: p.ReplyMarkup}
}

// inlineCachedDocument is shared by the cached results that reference a
// document by file_id: the kind names the result type, and Title and
// Description are left out for the kinds that carry none.
type inlineCachedDocument struct {
	Kind        string
	FileID      string
	ID          string
	Title       string
	Description string
	Content     inlineContent
}

// tl builds the document result.
func (d inlineCachedDocument) tl() (tg.InputBotInlineResultClass, error) {
	if d.FileID == "" {
		return nil, fmt.Errorf("inline %s result %q: file id is empty", d.Kind, d.ID)
	}
	id, err := inlineResultID(d.ID)
	if err != nil {
		return nil, err
	}
	document, err := inlineDocument(d.FileID)
	if err != nil {
		return nil, fmt.Errorf("inline %s result %q: decode file id: %w", d.Kind, d.ID, err)
	}
	send, err := d.Content.message()
	if err != nil {
		return nil, fmt.Errorf("inline %s result %q: %w", d.Kind, d.ID, err)
	}
	return &tg.InputBotInlineResultDocument{
		ID:          id,
		Type:        d.Kind,
		Title:       d.Title,
		Description: d.Description,
		Document:    document,
		SendMessage: send,
	}, nil
}

// InlineCachedGif builds an inline GIF result referencing a GIF the bot has
// already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedGif{GIFFileID: fileID}).TL()
type InlineCachedGif struct {
	// GIFFileID is the file_id of the GIF.
	GIFFileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Title     string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// InvertMedia shows the caption above the GIF.
	InvertMedia bool
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (g *InlineCachedGif) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "gif", FileID: g.GIFFileID, ID: g.ID, Title: g.Title, Content: g.content()}.tl()
}

func (g *InlineCachedGif) content() inlineContent {
	return inlineContent{Text: g.Text, ParseMode: g.ParseMode, Entities: g.Entities, InvertMedia: g.InvertMedia, Content: g.Content, ReplyMarkup: g.ReplyMarkup}
}

// InlineCachedMpeg4Gif builds an inline MP4 result shown as a GIF, referencing
// a video the bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedMpeg4Gif{MPEG4FileID: fileID}).TL()
type InlineCachedMpeg4Gif struct {
	// MPEG4FileID is the file_id of the video.
	MPEG4FileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Title     string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// InvertMedia shows the caption above the video.
	InvertMedia bool
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (g *InlineCachedMpeg4Gif) TL() (tg.InputBotInlineResultClass, error) {
	// The result is announced as a GIF, the type both the MP4 results carry.
	return inlineCachedDocument{Kind: "gif", FileID: g.MPEG4FileID, ID: g.ID, Title: g.Title, Content: g.content()}.tl()
}

func (g *InlineCachedMpeg4Gif) content() inlineContent {
	return inlineContent{Text: g.Text, ParseMode: g.ParseMode, Entities: g.Entities, InvertMedia: g.InvertMedia, Content: g.Content, ReplyMarkup: g.ReplyMarkup}
}

// InlineCachedAnimation builds an inline GIF result referencing an animation
// the bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedAnimation{AnimationFileID: fileID}).TL()
type InlineCachedAnimation struct {
	// AnimationFileID is the file_id of the animation.
	AnimationFileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Title     string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (a *InlineCachedAnimation) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "gif", FileID: a.AnimationFileID, ID: a.ID, Title: a.Title, Content: a.content()}.tl()
}

func (a *InlineCachedAnimation) content() inlineContent {
	return inlineContent{Text: a.Text, ParseMode: a.ParseMode, Entities: a.Entities, Content: a.Content, ReplyMarkup: a.ReplyMarkup}
}

// InlineCachedVideo builds an inline video result referencing a video the bot
// has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedVideo{VideoFileID: fileID, Title: "Demo"}).TL()
type InlineCachedVideo struct {
	// VideoFileID is the file_id of the video.
	VideoFileID string
	Title       string
	Description string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (v *InlineCachedVideo) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "video", FileID: v.VideoFileID, ID: v.ID, Title: v.Title, Description: v.Description, Content: v.content()}.tl()
}

func (v *InlineCachedVideo) content() inlineContent {
	return inlineContent{Text: v.Text, ParseMode: v.ParseMode, Entities: v.Entities, Content: v.Content, ReplyMarkup: v.ReplyMarkup}
}

// InlineCachedAudio builds an inline audio result referencing an audio file
// the bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedAudio{AudioFileID: fileID}).TL()
type InlineCachedAudio struct {
	// AudioFileID is the file_id of the audio file.
	AudioFileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (a *InlineCachedAudio) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "audio", FileID: a.AudioFileID, ID: a.ID, Content: a.content()}.tl()
}

func (a *InlineCachedAudio) content() inlineContent {
	return inlineContent{Text: a.Text, ParseMode: a.ParseMode, Entities: a.Entities, Content: a.Content, ReplyMarkup: a.ReplyMarkup}
}

// InlineCachedVoice builds an inline voice message result referencing a voice
// message the bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedVoice{VoiceFileID: fileID, Title: "Note"}).TL()
type InlineCachedVoice struct {
	// VoiceFileID is the file_id of the voice message.
	VoiceFileID string
	Title       string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (v *InlineCachedVoice) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "voice", FileID: v.VoiceFileID, ID: v.ID, Title: v.Title, Content: v.content()}.tl()
}

func (v *InlineCachedVoice) content() inlineContent {
	return inlineContent{Text: v.Text, ParseMode: v.ParseMode, Entities: v.Entities, Content: v.Content, ReplyMarkup: v.ReplyMarkup}
}

// InlineCachedDocument builds an inline file result referencing a document
// the bot has already seen, by its file_id.
//
// Example:
//
//	result, err := (&types.InlineCachedDocument{DocumentFileID: fileID, Title: "Archive"}).TL()
type InlineCachedDocument struct {
	// DocumentFileID is the file_id of the document.
	DocumentFileID string
	Title          string
	Description    string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID        string
	Text      string
	ParseMode ParseMode
	// Entities overrides ParseMode parsing when non-empty.
	Entities []tg.MessageEntityClass
	// Content replaces the caption message when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (d *InlineCachedDocument) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "file", FileID: d.DocumentFileID, ID: d.ID, Title: d.Title, Description: d.Description, Content: d.content()}.tl()
}

func (d *InlineCachedDocument) content() inlineContent {
	return inlineContent{Text: d.Text, ParseMode: d.ParseMode, Entities: d.Entities, Content: d.Content, ReplyMarkup: d.ReplyMarkup}
}

// InlineCachedSticker builds an inline sticker result referencing a sticker
// the bot has already seen, by its file_id. Stickers carry no caption.
//
// Example:
//
//	result, err := (&types.InlineCachedSticker{StickerFileID: fileID}).TL()
type InlineCachedSticker struct {
	// StickerFileID is the file_id of the sticker.
	StickerFileID string
	// ID identifies the result for the query. A random one is used when
	// empty.
	ID string
	// Content replaces the empty message sent with the sticker when set.
	Content     InlineMessageContent
	ReplyMarkup tg.ReplyMarkupClass
}

// TL builds the inline result.
func (s *InlineCachedSticker) TL() (tg.InputBotInlineResultClass, error) {
	return inlineCachedDocument{Kind: "sticker", FileID: s.StickerFileID, ID: s.ID, Content: s.content()}.tl()
}

func (s *InlineCachedSticker) content() inlineContent {
	return inlineContent{Content: s.Content, ReplyMarkup: s.ReplyMarkup}
}
