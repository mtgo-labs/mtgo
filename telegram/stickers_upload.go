package telegram

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/mtgo-labs/mtgo/telegram/types"
	"github.com/mtgo-labs/mtgo/tg"
)

// StickerFormat is the file format of a sticker.
type StickerFormat string

const (
	// StickerFormatStatic is a still sticker. PNG files are converted to WEBP
	// by the server.
	StickerFormatStatic StickerFormat = "static"
	// StickerFormatAnimated is an animated sticker in the TGS format.
	StickerFormatAnimated StickerFormat = "animated"
	// StickerFormatVideo is a video sticker in the WEBM format.
	StickerFormatVideo StickerFormat = "video"
)

// UploadStickerFileOption configures [StickerMethods.UploadStickerFile].
type UploadStickerFileOption struct {
	// Format is the format of the sticker. It selects the file name and MIME
	// type of the upload. The default derives the format from the file name
	// extension: .tgs is animated, .webm is video, anything else is static.
	Format StickerFormat
	// OwnerID is the user who owns the sticker set the sticker is made for.
	// Zero uploads for the logged-in user.
	OwnerID int64
	// Emoji lists the emoji the sticker shows, such as "😀".
	Emoji []string
	// MaskPosition places a mask sticker relative to a face. Setting it marks
	// the sticker as a mask.
	MaskPosition *tg.MaskCoords
	// Keywords lists up to 20 search keywords of at most 64 characters each.
	Keywords []string
}

// UploadStickerFile uploads a local sticker file and returns the sticker set
// item that [StickerMethods.AddStickerToSet],
// [StickerMethods.CreateStickerSet], and [StickerMethods.ReplaceSticker]
// take. A file ID or an (ID, access hash, file reference) input skips the
// upload and wraps the document already on Telegram.
//
// The file must fit in a 512x512 square. A static sticker can be a PNG or a
// WEBP file, an animated sticker a TGS file, and a video sticker a WEBM file.
//
// Returns an error if:
//   - the input is empty or a URL
//   - Format is not a known sticker format
//   - the upload or the RPC call fails
//
// Example:
//
//	item, err := client.UploadStickerFile(ctx, types.Path("smile.png"),
//	    &telegram.UploadStickerFileOption{Emoji: []string{"😀"}})
//	if err != nil {
//		log.Fatal(err)
//	}
//	_, err = client.AddStickerToSet(ctx, set, item)
func (c *StickerMethods) UploadStickerFile(ctx context.Context, file *InputFile, opts ...*UploadStickerFileOption) (*tg.InputStickerSetItem, error) {
	if err := c.ensureConnectedContext(ctx); err != nil {
		return nil, err
	}
	if file == nil {
		return nil, ErrMediaNil
	}
	opt := getOptDef(&UploadStickerFileOption{}, opts...)

	// A document already on Telegram needs no upload.
	if file.GetFileID() != "" || file.GetID() != 0 {
		media, err := resolveFile(ctx, file, c.Client, mediaKindSticker)
		if err != nil {
			return nil, fmt.Errorf("upload sticker file: %w", err)
		}
		document, ok := media.(*tg.InputMediaDocument)
		if !ok {
			return nil, fmt.Errorf("upload sticker file: the input is not a document")
		}
		return stickerSetItem(document.ID, opt), nil
	}
	if file.GetURL() != "" {
		return nil, fmt.Errorf("upload sticker file: %q is a URL; pass a local file or a file ID", file.GetURL())
	}

	// Opening a path names the file, which the format is derived from.
	if file.GetPath() != "" && file.GetReader() == nil {
		if err := openFile(file); err != nil {
			return nil, err
		}
		defer func() {
			if closer, ok := file.GetReader().(io.Closer); ok {
				_ = closer.Close()
			}
		}()
	}
	if file.GetReader() == nil {
		return nil, ErrInputFileEmpty
	}

	format := opt.Format
	if format == "" {
		format = stickerFormatFromName(file.GetFileName())
	}
	fileName, mimeType, err := stickerFileDescription(format, file.GetFileName())
	if err != nil {
		return nil, err
	}

	document, err := c.uploadStickerDocument(ctx, file, opt.OwnerID, fileName, mimeType, opt)
	if err != nil {
		return nil, err
	}
	return stickerSetItem(document, opt), nil
}

// uploadStickerDocument uploads a local sticker file with the sticker
// attributes and returns the uploaded document.
func (c *StickerMethods) uploadStickerDocument(ctx context.Context, file *InputFile, ownerID int64, fileName, mimeType string, opt *UploadStickerFileOption) (*tg.InputDocument, error) {
	uploaded, err := c.UploadFile(ctx, file.GetReader(), fileName, file.GetFileSize(), nil)
	if err != nil {
		return nil, fmt.Errorf("upload sticker file: %w", err)
	}
	media := &tg.InputMediaUploadedDocument{
		File:     uploaded.File,
		MimeType: mimeType,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeFilename{FileName: fileName},
			&tg.DocumentAttributeSticker{
				Alt:        strings.Join(opt.Emoji, ""),
				Stickerset: &tg.InputStickerSetEmpty{},
				Mask:       opt.MaskPosition != nil,
				MaskCoords: opt.MaskPosition,
			},
		},
	}
	peer, err := resolvePeer(ctx, c.Client, ownerID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	result, err := c.Raw().MessagesUploadMedia(ctx, &tg.MessagesUploadMediaRequest{
		Peer:  peer,
		Media: media,
	})
	if err != nil {
		return nil, fmt.Errorf("upload sticker file: %w", err)
	}
	uploadedMedia, ok := result.(*tg.MessageMediaDocument)
	if !ok {
		return nil, fmt.Errorf("upload sticker file: unexpected result %T", result)
	}
	document, ok := uploadedMedia.Document.(*tg.Document)
	if !ok {
		return nil, fmt.Errorf("upload sticker file: no document returned, got %T", uploadedMedia.Document)
	}
	return &tg.InputDocument{
		ID:            document.ID,
		AccessHash:    document.AccessHash,
		FileReference: document.FileReference,
	}, nil
}

// stickerSetItem builds the sticker set item of an uploaded document.
func stickerSetItem(document tg.InputDocumentClass, opt *UploadStickerFileOption) *tg.InputStickerSetItem {
	return &tg.InputStickerSetItem{
		Document:   document,
		Emoji:      strings.Join(opt.Emoji, ""),
		MaskCoords: opt.MaskPosition,
		Keywords:   strings.Join(opt.Keywords, ","),
	}
}

// stickerFormatFromName derives the sticker format from a file name
// extension; names without a known extension are static stickers.
func stickerFormatFromName(name string) StickerFormat {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".tgs":
		return StickerFormatAnimated
	case ".webm":
		return StickerFormatVideo
	}
	return StickerFormatStatic
}

// stickerFileDescription returns the file name and MIME type sent with an
// uploaded sticker. A file name whose extension matches the format is kept.
func stickerFileDescription(format StickerFormat, name string) (string, string, error) {
	var fileName, mimeType string
	switch format {
	case StickerFormatStatic:
		// A static sticker is a PNG or a WEBP file.
		fileName, mimeType = "sticker.png", "image/png"
	case StickerFormatAnimated:
		fileName, mimeType = "sticker.tgs", "application/x-tgsticker"
	case StickerFormatVideo:
		fileName, mimeType = "sticker.webm", "video/webm"
	default:
		return "", "", fmt.Errorf("upload sticker file: unknown sticker format %q", format)
	}
	if stickerFormatFromName(name) == format && filepath.Ext(name) != "" {
		fileName = name
		// Only the static format has more than one file type.
		if format == StickerFormatStatic {
			if guessed := GuessMIMEType(name); guessed != "" && guessed != "application/octet-stream" {
				mimeType = guessed
			}
		}
	}
	return fileName, mimeType, nil
}

// SearchStickersByEmojiOption configures [StickerMethods.SearchStickersByEmoji].
type SearchStickersByEmojiOption struct {
	// Query narrows the search by sticker text, such as the name of the
	// sticker set or of the sticker.
	Query string
	// CustomEmoji searches custom emoji instead of stickers.
	CustomEmoji bool
	// LanguageCodes prefers stickers localized in these language codes
	// (ISO 639-1).
	LanguageCodes []string
	// Limit is the maximum number of stickers to return across all pages. Zero
	// returns every sticker; a negative value counts like its absolute value.
	Limit int
	// Offset starts the listing at the page the server names with this value.
	Offset int32
}

// SearchStickersByEmoji searches the stickers of public sticker sets that
// correspond to any of the given emoji, such as "😀", fetching as many pages
// as needed to reach the limit (0 returns every sticker).
//
// Returns an error if the RPC call fails.
//
// Example:
//
//	stickers, err := client.SearchStickersByEmoji(ctx, []string{"😀"},
//	    &telegram.SearchStickersByEmojiOption{Limit: 50})
func (c *StickerMethods) SearchStickersByEmoji(ctx context.Context, emojis []string, opts ...*SearchStickersByEmojiOption) ([]*types.Sticker, error) {
	opt := getOptDef(&SearchStickersByEmojiOption{}, opts...)
	c.Log.Debugf("SearchStickersByEmoji emojis=%q query=%q", emojis, opt.Query)

	total := absListingTotal(opt.Limit)
	size := int32(pageLimit(total, 100))
	var stickers []*types.Sticker
	for offset := opt.Offset; ; {
		result, err := c.Raw().MessagesSearchStickers(ctx, &tg.MessagesSearchStickersRequest{
			Emojis:   opt.CustomEmoji,
			Q:        opt.Query,
			Emoticon: strings.Join(emojis, ""),
			LangCode: opt.LanguageCodes,
			Offset:   offset,
			Limit:    size,
		})
		if err != nil {
			return nil, fmt.Errorf("search stickers by emoji: %w", err)
		}
		page, ok := result.(*tg.MessagesFoundStickers)
		if !ok {
			break
		}
		found := parseStickerDocuments(page.Stickers)
		if len(found) == 0 {
			break
		}
		stickers = append(stickers, found...)
		if len(stickers) >= total {
			break
		}
		// The server names the offset of the next page; zero ends the listing.
		if page.NextOffset == 0 {
			break
		}
		offset = page.NextOffset
	}
	if stickers == nil {
		stickers = []*types.Sticker{}
	}
	return trimListing(stickers, total), nil
}
