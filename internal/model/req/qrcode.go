package req

// PreviewQRCodeParams - request body of POST /api/v1/qrcode/preview
//
// scheme: the protocol scheme the client extracts from the QR code (for `potato://channel?...` only `potato` is reported,
//
//	without `://`, path or query). It is only checked whether it is a valid Mosavi App own-protocol scheme.
//
// Only `required` guards against missing / empty (-> 4601); the length limit (128) and format (regex
// `^[A-Za-z][A-Za-z0-9+.-]*$`) are validated manually by the handler (-> 4602), to distinguish "invalid format" from "missing".
type PreviewQRCodeParams struct {
	Scheme string `json:"scheme" binding:"required"`
}
