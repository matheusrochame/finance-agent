package channels

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

var (
	brtLoc             = time.FixedZone("America/Sao_Paulo", -3*3600)
	reSlackMention     = regexp.MustCompile(`<@[A-Z0-9]+(?:\|[^>]+)?>`)
	reSlackLink        = regexp.MustCompile(`<(https?://[^|>]+)\|([^>]+)>`)
	reSlackBareLink    = regexp.MustCompile(`<(https?://[^>]+)>`)
	reSlackSpecialTag  = regexp.MustCompile(`<!(?:channel|here|everyone)(?:\|[^>]+)?>`)
	reMultiSpace       = regexp.MustCompile(`\s+`)
	reEmailSignOffLine = regexp.MustCompile(`(?i)^(obrigad[oa]|atenciosamente|abs|abra[çc]os|grato|grata|att\.?|cordialmente|melhores cumprimentos)[,!.\s]*$`)
	reEmailGreeting    = regexp.MustCompile(`(?i)^(ol[áa]|oi|bom dia|boa tarde|boa noite)[,!.\s]*(time financeiro|financeiro|pessoal|equipe)?[,!.\s]*$`)
	reQuoteHeader      = regexp.MustCompile(`(?i)^(em .+ escreveu:|on .+ wrote:|de:\s|from:\s|-----mensagem original-----|--- original message ---)`)
	reDisclaimerLine   = regexp.MustCompile(`(?i)(aviso legal|esta mensagem [eé] confidencial|confidentiality notice|privilegiada)`)
)

// CSVPayload matches one real-time request coming from the Form/CSV channel.
type CSVPayload struct {
	IDPedido    string `json:"id_pedido"`
	ThreadID    string `json:"thread_id,omitempty"`
	DataHora    string `json:"data_hora"`
	Solicitante string `json:"solicitante"`
	Email       string `json:"email"`
	Area        string `json:"area"`
	Texto       string `json:"texto"`
}

// SlackPayload matches one real-time event coming from Slack.
type SlackPayload struct {
	PedidoID string `json:"pedido_id"`
	ThreadTS string `json:"thread_ts,omitempty"`
	ThreadID string `json:"thread_id,omitempty"`
	TS       string `json:"ts"`
	User     string `json:"user"`
	UserName string `json:"user_name"`
	Text     string `json:"text"`
}

// EmailPayload wraps a raw .eml file payload with its id_pedido.
type EmailPayload struct {
	IDPedido string `json:"id_pedido"`
	ThreadID string `json:"thread_id,omitempty"`
	RawEML   string `json:"raw_eml"`
}

// NormalizeCSV converts a CSV/form request into a channel-independent NormalizedRequest.
func NormalizeCSV(p CSVPayload) (domain.NormalizedRequest, error) {
	if strings.TrimSpace(p.IDPedido) == "" {
		return domain.NormalizedRequest{}, fmt.Errorf("csv payload missing id_pedido")
	}
	ts, err := parseFlexibleTime(p.DataHora)
	if err != nil {
		ts = time.Now().In(brtLoc)
	}
	clean := cleanWhitespace(p.Texto)
	return domain.NormalizedRequest{
		IDPedido:      strings.TrimSpace(p.IDPedido),
		ThreadID:      strings.TrimSpace(p.ThreadID),
		Canal:         domain.ChannelCSV,
		RemetenteID:   strings.ToLower(strings.TrimSpace(p.Email)),
		RemetenteNome: strings.TrimSpace(p.Solicitante),
		AreaInformada: strings.TrimSpace(p.Area),
		RecebidoEm:    ts,
		TextoOriginal: p.Texto,
		TextoLimpo:    clean,
	}, nil
}

// NormalizeSlack converts a Slack message event into a channel-independent NormalizedRequest.
func NormalizeSlack(p SlackPayload) (domain.NormalizedRequest, error) {
	if strings.TrimSpace(p.PedidoID) == "" {
		return domain.NormalizedRequest{}, fmt.Errorf("slack payload missing pedido_id")
	}
	ts := parseSlackTS(p.TS)
	clean := cleanSlackText(p.Text)
	threadID := strings.TrimSpace(p.ThreadID)
	if threadID == "" {
		threadID = strings.TrimSpace(p.ThreadTS)
	}
	return domain.NormalizedRequest{
		IDPedido:      strings.TrimSpace(p.PedidoID),
		ThreadID:      threadID,
		Canal:         domain.ChannelSlack,
		RemetenteID:   strings.TrimSpace(p.User),
		RemetenteNome: strings.TrimSpace(p.UserName),
		RecebidoEm:    ts,
		TextoOriginal: p.Text,
		TextoLimpo:    clean,
	}, nil
}

// NormalizeEmail parses a raw .eml message, preserving sender, temporal anchor, thread headers, and noise-stripped body.
func NormalizeEmail(idPedido string, rawEML []byte) (domain.NormalizedRequest, error) {
	if strings.TrimSpace(idPedido) == "" {
		return domain.NormalizedRequest{}, fmt.Errorf("email payload missing id_pedido")
	}
	msg, err := mail.ReadMessage(bytes.NewReader(rawEML))
	if err != nil {
		return domain.NormalizedRequest{}, fmt.Errorf("parse .eml: %w", err)
	}

	var senderEmail, senderName string
	if fromHdr := msg.Header.Get("From"); fromHdr != "" {
		if addr, err := mail.ParseAddress(fromHdr); err == nil {
			senderEmail = strings.ToLower(strings.TrimSpace(addr.Address))
			senderName = decodeMIMEHeader(addr.Name)
		} else {
			senderEmail = strings.ToLower(strings.TrimSpace(fromHdr))
		}
	}

	receivedAt := time.Now().In(brtLoc)
	if dateHdr := msg.Header.Get("Date"); dateHdr != "" {
		if parsed, err := mail.ParseDate(dateHdr); err == nil {
			receivedAt = parsed.In(brtLoc)
		}
	}

	// Correlate email threads via References root -> In-Reply-To -> Message-ID.
	threadID := extractEmailThreadID(msg.Header)

	subject := decodeMIMEHeader(msg.Header.Get("Subject"))
	body, err := extractEmailBody(msg)
	if err != nil {
		return domain.NormalizedRequest{}, fmt.Errorf("read email body: %w", err)
	}

	clean := cleanEmailBody(body)
	return domain.NormalizedRequest{
		IDPedido:      strings.TrimSpace(idPedido),
		ThreadID:      threadID,
		Canal:         domain.ChannelEmail,
		RemetenteID:   senderEmail,
		RemetenteNome: senderName,
		RecebidoEm:    receivedAt,
		Assunto:       subject,
		TextoOriginal: body,
		TextoLimpo:    clean,
	}, nil
}

func extractEmailThreadID(h mail.Header) string {
	if refs := strings.Fields(h.Get("References")); len(refs) > 0 {
		return strings.Trim(refs[0], "<>")
	}
	if inReply := strings.TrimSpace(h.Get("In-Reply-To")); inReply != "" {
		return strings.Trim(inReply, "<>")
	}
	if msgID := strings.TrimSpace(h.Get("Message-ID")); msgID != "" {
		return strings.Trim(msgID, "<>")
	}
	return ""
}

func extractEmailBody(msg *mail.Message) (string, error) {
	ct := msg.Header.Get("Content-Type")
	if ct == "" {
		return decodeTransfer(msg.Body, msg.Header.Get("Content-Transfer-Encoding"))
	}
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil {
		return decodeTransfer(msg.Body, msg.Header.Get("Content-Transfer-Encoding"))
	}
	if strings.HasPrefix(mediaType, "multipart/") && params["boundary"] != "" {
		mr := multipart.NewReader(msg.Body, params["boundary"])
		var fallback string
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
			pct := part.Header.Get("Content-Type")
			text, _ := decodeTransfer(part, part.Header.Get("Content-Transfer-Encoding"))
			if strings.HasPrefix(strings.ToLower(pct), "text/plain") || pct == "" {
				return text, nil
			}
			if fallback == "" {
				fallback = text
			}
		}
		return fallback, nil
	}
	return decodeTransfer(msg.Body, msg.Header.Get("Content-Transfer-Encoding"))
}

func decodeTransfer(r io.Reader, cte string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(cte)) {
	case "quoted-printable":
		b, err := io.ReadAll(quotedprintable.NewReader(r))
		return string(b), err
	case "base64":
		b, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, r))
		return string(b), err
	default:
		b, err := io.ReadAll(r)
		return string(b), err
	}
}

func decodeMIMEHeader(raw string) string {
	dec := new(mime.WordDecoder)
	out, err := dec.DecodeHeader(raw)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(out)
}

func cleanEmailBody(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var kept []string
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		// Stop at quoted reply history, signature separators, sign-offs, or legal disclaimers.
		if line == "--" || line == "---" || strings.HasPrefix(line, ">") {
			break
		}
		if reQuoteHeader.MatchString(line) || reDisclaimerLine.MatchString(line) {
			break
		}
		if reEmailSignOffLine.MatchString(line) {
			break
		}
		if len(kept) == 0 && reEmailGreeting.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return cleanWhitespace(body)
	}
	return cleanWhitespace(strings.Join(kept, " "))
}

func cleanSlackText(text string) string {
	out := reSlackMention.ReplaceAllString(text, " ")
	out = reSlackSpecialTag.ReplaceAllString(out, " ")
	out = reSlackLink.ReplaceAllString(out, "$2")
	out = reSlackBareLink.ReplaceAllString(out, " ")
	return cleanWhitespace(out)
}

func cleanWhitespace(s string) string {
	return strings.TrimSpace(reMultiSpace.ReplaceAllString(s, " "))
}

func parseSlackTS(ts string) time.Time {
	s := strings.TrimSpace(ts)
	if s == "" {
		return time.Now().In(brtLoc)
	}
	parts := strings.SplitN(s, ".", 2)
	sec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Now().In(brtLoc)
	}
	return time.Unix(sec, 0).In(brtLoc)
}

func parseFlexibleTime(s string) (time.Time, error) {
	trimmed := strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, trimmed, brtLoc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unparseable timestamp %q", s)
}
