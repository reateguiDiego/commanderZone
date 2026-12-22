package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"unicode"
)

type adminInlineImage struct {
	id, filename, contentType string
	content                   []byte
}
type adminEmailContent struct {
	html   string
	images []adminInlineImage
}

var adminLinkPattern = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
var adminImagePattern = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)\s]+)\)$`)
var adminDataImagePattern = regexp.MustCompile(`(?i)^data:(image/(?:png|jpe?g|gif|webp));base64,([A-Za-z0-9+/=]+)$`)
var adminRulePattern = regexp.MustCompile(`^-{3,}$`)

func adminInline(text, base string) string {
	var result strings.Builder
	offset := 0
	for _, m := range adminLinkPattern.FindAllStringSubmatchIndex(text, -1) {
		result.WriteString(html.EscapeString(text[offset:m[0]]))
		label, u := text[m[2]:m[3]], text[m[4]:m[5]]
		lower := strings.ToLower(u)
		relative := strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.Contains(u, "\\")
		if relative || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
			if relative {
				u = strings.TrimRight(base, "/") + u
			}
			result.WriteString(fmt.Sprintf(`<a href="%s" style="color:#f1c84b;font-weight:700;text-decoration:underline;">%s</a>`, html.EscapeString(u), html.EscapeString(label)))
		} else {
			result.WriteString(html.EscapeString(text[m[0]:m[1]]))
		}
		offset = m[1]
	}
	result.WriteString(html.EscapeString(text[offset:]))
	return result.String()
}

func renderAdminEmail(subject, body, base string) adminEmailContent {
	result := adminEmailContent{}
	blocks, paragraph, items := []string{}, []string{}, []string{}
	flushParagraph := func() {
		if len(paragraph) > 0 {
			blocks = append(blocks, `<p style="margin:0 0 18px;color:#d7d7d7;font-family:Arial,sans-serif;font-size:16px;line-height:1.6;">`+strings.Join(paragraph, "<br>")+"</p>")
			paragraph = nil
		}
	}
	flushList := func() {
		if len(items) > 0 {
			blocks = append(blocks, `<ul style="margin:0 0 18px;padding-left:22px;color:#d7d7d7;font-family:Arial,sans-serif;font-size:16px;line-height:1.6;">`+strings.Join(items, "")+"</ul>")
			items = nil
		}
	}
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimRightFunc(raw, unicode.IsSpace)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flushParagraph()
			flushList()
			continue
		}
		if adminRulePattern.MatchString(trimmed) {
			flushParagraph()
			flushList()
			blocks = append(blocks, `<hr style="height:1px;margin:24px 0;border:0;background:#d4af37;">`)
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			flushParagraph()
			flushList()
			blocks = append(blocks, `<h2 style="margin:0 0 14px;color:#f1c84b;font-family:Arial,sans-serif;font-size:22px;line-height:1.25;">`+html.EscapeString(strings.TrimSpace(trimmed[3:]))+"</h2>")
			continue
		}
		if match := adminImagePattern.FindStringSubmatch(trimmed); match != nil {
			alt, source := strings.TrimSpace(match[1]), strings.TrimSpace(match[2])
			lower := strings.ToLower(source)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				image := adminDataImagePattern.FindStringSubmatch(source)
				source = ""
				if image != nil {
					data, err := base64.StdEncoding.DecodeString(image[2])
					if err != nil {
						data, err = base64.RawStdEncoding.DecodeString(image[2])
					}
					if err == nil && len(data) > 0 {
						kind := strings.ToLower(image[1])
						if kind == "image/jpg" {
							kind = "image/jpeg"
						}
						extension := strings.TrimPrefix(kind, "image/")
						if extension == "jpeg" {
							extension = "jpg"
						}
						position := len(result.images) + 1
						id := fmt.Sprintf("admin-message-image-%d@commanderzone", position)
						result.images = append(result.images, adminInlineImage{id, fmt.Sprintf("message-image-%d.%s", position, extension), kind, data})
						source = "cid:" + id
					}
				}
			}
			if source != "" {
				flushParagraph()
				flushList()
				caption := ""
				if alt != "" {
					caption = `<figcaption style="margin-top:8px;color:#a6a6a6;font-family:Arial,sans-serif;font-size:12px;line-height:1.4;">` + html.EscapeString(alt) + "</figcaption>"
				}
				blocks = append(blocks, fmt.Sprintf(`<figure style="margin:0 0 20px;text-align:center;"><img src="%s" alt="%s" style="display:block;width:auto;max-width:100%%;max-height:320px;margin:0 auto;border:0;border-radius:8px;">%s</figure>`, html.EscapeString(source), html.EscapeString(alt), caption))
				continue
			}
		}
		if strings.HasPrefix(trimmed, "- ") {
			flushParagraph()
			items = append(items, `<li style="margin:0 0 6px;">`+adminInline(strings.TrimSpace(trimmed[2:]), base)+"</li>")
			continue
		}
		flushList()
		paragraph = append(paragraph, adminInline(line, base))
	}
	flushParagraph()
	flushList()
	result.html = fmt.Sprintf(`<!doctype html>
<html lang="en"><body style="margin:0;padding:0;background:#111111;">
<table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="width:100%%;background:#111111;"><tr><td align="center" style="padding:32px 16px;">
<table role="presentation" width="600" cellspacing="0" cellpadding="0" border="0" style="width:100%%;max-width:600px;background:#1c1c1c;border:1px solid #51451c;border-radius:12px;">
<tr><td style="padding:28px 28px 8px;color:#f1c84b;font-family:Arial,sans-serif;font-size:14px;font-weight:700;letter-spacing:.08em;text-transform:uppercase;">CommanderZone</td></tr>
<tr><td style="padding:8px 28px 12px;"><h1 style="margin:0;color:#ffffff;font-family:Arial,sans-serif;font-size:26px;line-height:1.25;">%s</h1></td></tr>
<tr><td style="padding:12px 28px 28px;">%s</td></tr>
</table></td></tr></table></body></html>`, html.EscapeString(subject), strings.Join(blocks, "\n"))
	return result
}

func adminEmailMIME(from, to mail.Address, subject, body string, rendered adminEmailContent) (string, error) {
	var alternative bytes.Buffer
	alt := multipart.NewWriter(&alternative)
	textPart := func(w *multipart.Writer, kind, text string) error {
		header := textproto.MIMEHeader{"Content-Type": {kind + "; charset=UTF-8"}, "Content-Transfer-Encoding": {"quoted-printable"}}
		part, err := w.CreatePart(header)
		if err != nil {
			return err
		}
		qp := quotedprintable.NewWriter(part)
		if _, err = io.WriteString(qp, text); err != nil {
			return err
		}
		return qp.Close()
	}
	if err := textPart(alt, "text/plain", body); err != nil {
		return "", err
	}
	if err := textPart(alt, "text/html", rendered.html); err != nil {
		return "", err
	}
	if err := alt.Close(); err != nil {
		return "", err
	}
	contentType := mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": alt.Boundary()})
	content := alternative.String()
	if len(rendered.images) > 0 {
		var related bytes.Buffer
		root := multipart.NewWriter(&related)
		part, err := root.CreatePart(textproto.MIMEHeader{"Content-Type": {contentType}})
		if err != nil {
			return "", err
		}
		if _, err = io.WriteString(part, content); err != nil {
			return "", err
		}
		for _, image := range rendered.images {
			part, err = root.CreatePart(textproto.MIMEHeader{"Content-Type": {mime.FormatMediaType(image.contentType, map[string]string{"name": image.filename})}, "Content-Disposition": {mime.FormatMediaType("inline", map[string]string{"filename": image.filename})}, "Content-Id": {"<" + image.id + ">"}, "Content-Transfer-Encoding": {"base64"}})
			if err != nil {
				return "", err
			}
			encoded := base64.StdEncoding.EncodeToString(image.content)
			for len(encoded) > 76 {
				if _, err = io.WriteString(part, encoded[:76]+"\r\n"); err != nil {
					return "", err
				}
				encoded = encoded[76:]
			}
			if _, err = io.WriteString(part, encoded+"\r\n"); err != nil {
				return "", err
			}
		}
		if err = root.Close(); err != nil {
			return "", err
		}
		contentType = mime.FormatMediaType("multipart/related", map[string]string{"boundary": root.Boundary()})
		content = related.String()
	}
	return fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n%s", from.String(), to.String(), mime.QEncoding.Encode("UTF-8", subject), contentType, content), nil
}
