package types

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/mtgo-labs/mtgo/telegram/fileid"
	"github.com/mtgo-labs/mtgo/tg"
)

// ChatPhoto represents a chat or user profile photo with small and big variants,
// stripped thumbnail, and data center information.
//
// Example:
//
//	if chat.Photo != nil {
//	    fmt.Printf("Photo DC: %d, animated: %v\n", chat.Photo.DcID, chat.Photo.HasAnimation)
//	}
type ChatPhoto struct {
	SmallFileID        string
	SmallPhotoUniqueID string
	BigFileID          string
	BigPhotoUniqueID   string
	HasAnimation       bool
	IsPersonal         bool
	StrippedThumb      []byte
	DcID               int32
}

func parseUserProfilePhoto(photo tg.UserProfilePhotoClass) *ChatPhoto {
	if photo == nil {
		return nil
	}
	switch p := photo.(type) {
	case *tg.UserProfilePhotoEmpty:
		return nil
	case *tg.UserProfilePhoto:
		cp := &ChatPhoto{
			HasAnimation:  p.HasVideo,
			IsPersonal:    p.Personal,
			StrippedThumb: p.StrippedThumb,
			DcID:          p.DCID,
		}
		cp.SmallPhotoUniqueID = fmt.Sprintf("%d", p.PhotoID)
		cp.BigPhotoUniqueID = fmt.Sprintf("%d", p.PhotoID)
		return cp
	}
	return nil
}

func parseChatPhoto(photo tg.ChatPhotoClass) *ChatPhoto {
	if photo == nil {
		return nil
	}
	switch p := photo.(type) {
	case *tg.ChatPhotoEmpty:
		return nil
	case *tg.ChatPhoto:
		cp := &ChatPhoto{
			HasAnimation:  p.HasVideo,
			StrippedThumb: p.StrippedThumb,
			DcID:          p.DCID,
		}
		cp.SmallPhotoUniqueID = fmt.Sprintf("%d", p.PhotoID)
		cp.BigPhotoUniqueID = fmt.Sprintf("%d", p.PhotoID)
		return cp
	}
	return nil
}

// ParseChatPhoto converts a photo of a profile photo history into a ChatPhoto
// whose file IDs download its smallest and largest versions.
func ParseChatPhoto(raw *tg.Photo) *ChatPhoto {
	if raw == nil {
		return nil
	}
	cp := &ChatPhoto{DcID: raw.DCID}
	cp.SmallPhotoUniqueID = fmt.Sprintf("%d", raw.ID)
	cp.BigPhotoUniqueID = cp.SmallPhotoUniqueID
	sizes := photoSizeLetters(raw.Sizes)
	if len(sizes) == 0 {
		return cp
	}
	encode := func(letter string) string {
		encoded, err := fileid.Encode(fileid.FileID{
			Type:          fileid.FileTypePhoto,
			DCID:          raw.DCID,
			ID:            raw.ID,
			AccessHash:    raw.AccessHash,
			FileReference: raw.FileReference,
			Source: fileid.PhotoSizeSource{
				Type:              fileid.ThumbnailSourceThumbnail,
				ThumbnailFileType: fileid.FileTypePhoto,
				ThumbnailSize:     int32(letter[0]),
			},
		})
		if err != nil {
			return ""
		}
		return encoded
	}
	cp.SmallFileID = encode(sizes[0])
	cp.BigFileID = encode(sizes[len(sizes)-1])
	return cp
}

// photoSizeLetters lists the type letters of the photo sizes, smallest first.
func photoSizeLetters(sizes []tg.PhotoSizeClass) []string {
	type area struct {
		letter string
		pixels int64
	}
	ordered := make([]area, 0, len(sizes))
	for _, s := range sizes {
		switch size := s.(type) {
		case *tg.PhotoSize:
			ordered = append(ordered, area{size.Type, int64(size.W) * int64(size.H)})
		case *tg.PhotoSizeProgressive:
			ordered = append(ordered, area{size.Type, int64(size.W) * int64(size.H)})
		}
	}
	slices.SortFunc(ordered, func(a, b area) int { return cmp.Compare(a.pixels, b.pixels) })
	letters := make([]string, 0, len(ordered))
	for _, size := range ordered {
		if size.letter != "" {
			letters = append(letters, size.letter)
		}
	}
	return letters
}

// InputChatPhotoPrevious references a previously used chat photo.
type InputChatPhotoPrevious struct {
	PhotoID int64
}

// InputChatPhotoStatic references a static image file for a chat photo.
type InputChatPhotoStatic struct {
	FileID     int64
	AccessHash int64
}

// InputChatPhotoAnimation references an animated file for a chat photo.
type InputChatPhotoAnimation struct {
	FileID     int64
	AccessHash int64
}
