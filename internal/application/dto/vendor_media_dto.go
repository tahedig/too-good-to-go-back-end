package dto

// VendorMediaUploadResponse is returned after uploading a vendor image.
type VendorMediaUploadResponse struct {
	ID          string `json:"id" example:"a1b2c3d4-e5f6-7890-abcd-ef1234567890"`
	URL         string `json:"url" example:"http://localhost:9000/tgtg-media/a1b2c3d4.jpg"`
	ContentType string `json:"content_type" example:"image/jpeg"`
	Size        int64  `json:"size" example:"124560"`
}
