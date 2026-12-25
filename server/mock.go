package main

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

// Mock mode (MOCK_LLM=true) streams a canned answer instead of calling Claude,
// so the chat UI can be tried without an API key. No tokens are used.

// mockErrorTrigger in a question makes the mock send an error event, to test the UI's error path.
const mockErrorTrigger = "mock-error"

// streamMock sends the same SSE events as the real handler: delta... then done (or error).
// It stops early when the browser aborts the request (Stop button).
func (h *askHandler) streamMock(c *gin.Context, question string, hits []Hit) {
	if strings.Contains(strings.ToLower(question), mockErrorTrigger) {
		msg := "Mock error: this is what a failed answer looks like."
		if hasThai(question) {
			msg = "ข้อผิดพลาดจำลอง: นี่คือหน้าตาเมื่อตอบคำถามไม่สำเร็จ"
		}
		sendEvent(c, "error", gin.H{"message": msg})
		return
	}

	ctx := c.Request.Context()
	for _, piece := range splitKeepSpaces(mockAnswer(question, hits, h.demo)) {
		select {
		case <-ctx.Done():
			return // the user pressed Stop; nobody is listening
		case <-time.After(h.mockDelay):
		}
		sendEvent(c, "delta", gin.H{"text": piece})
	}
	sendEvent(c, "done", gin.H{
		"stop_reason":   "end_turn",
		"input_tokens":  0,
		"output_tokens": 0,
		"mock":          true,
	})
}

// mockAnswer answers in Thai when the question has Thai letters, otherwise in English.
// It names the sections the search found and cites them like a real answer would.
// demo (the public showcase) quotes the best section instead; see demoAnswer.
func mockAnswer(question string, hits []Hit, demo bool) string {
	if demo {
		return demoAnswer(hasThai(question), hits)
	}
	q := strings.TrimSpace(question)
	if len([]rune(q)) > 80 {
		q = string([]rune(q)[:80]) + "…"
	}
	thai := hasThai(q)

	found := "Search found no manual section for this question, so a real answer would say the manual does not cover it."
	if thai {
		found = "ค้นไม่เจอท่อนไหนในคู่มือ คำตอบจริงจะบอกว่าคู่มือไม่ได้พูดถึงเรื่องนี้"
	}
	if len(hits) > 0 {
		found = "Search found " + strconv.Itoa(len(hits)) + " manual sections. The best match is \"" +
			hits[0].DocTitle + " › " + hits[0].Heading + "\" [1]."
		if thai {
			found = "ค้นเจอ " + strconv.Itoa(len(hits)) + " ท่อนในคู่มือ ท่อนที่ตรงที่สุดคือ \"" +
				hits[0].DocTitle + " › " + hits[0].Heading + "\" [1]"
		}
	}

	if thai {
		hint := "ใส่ ANTHROPIC_API_KEY ใน server/.env และลบ MOCK_LLM เพื่อใช้ Claude จริง"
		return "[mock] นี่คือคำตอบจำลอง ไม่ได้เรียก Claude จริง\n\n" +
			"คำถามของคุณ: \"" + q + "\"\n" + found + "\n\n" +
			"1. ข้อความนี้ส่งมาทีละคำ เพื่อทดสอบการแสดงผลแบบ streaming\n" +
			"2. กด Stop ระหว่างนี้เพื่อทดสอบการหยุดคำตอบ\n" +
			"3. พิมพ์ \"" + mockErrorTrigger + "\" ในคำถามเพื่อดูหน้าตาตอนเกิด error\n\n" + hint
	}
	hint := "Put ANTHROPIC_API_KEY in server/.env and remove MOCK_LLM to use Claude."
	return "[mock] This is a canned answer. Claude was not called.\n\n" +
		"Your question: \"" + q + "\"\n" + found + "\n\n" +
		"1. This text arrives word by word to test streaming in the UI.\n" +
		"2. Press Stop now to test cancelling an answer.\n" +
		"3. Put \"" + mockErrorTrigger + "\" in a question to see the error message.\n\n" + hint
}

// demoAnswer quotes the best manual section and points to the next one. Nothing is generated,
// so the public demo gives useful answers without a paid API.
func demoAnswer(thai bool, hits []Hit) string {
	if len(hits) == 0 {
		if thai {
			return "คู่มือไม่ได้พูดถึงเรื่องนี้ ลองเลือกจากคำถามตัวอย่างดูได้"
		}
		return "The manual does not cover this. Try one of the example questions."
	}
	best := hits[0]
	intro, also := "The closest section in the manual is", "See also"
	if thai {
		intro, also = "ส่วนที่ตรงที่สุดในคู่มือคือ", "ดูเพิ่มเติม"
	}
	out := intro + " **" + best.DocTitle + " › " + best.Heading + "** [1]\n\n" + stripComments(best.Text)
	if len(hits) > 1 {
		out += "\n\n" + also + ": " + hits[1].DocTitle + " › " + hits[1].Heading + " [2]"
	}
	return out
}

func hasThai(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Thai, r) {
			return true
		}
	}
	return false
}

// splitKeepSpaces splits text into pieces that each end with their trailing spaces/newlines,
// so joining the pieces gives back the original text. Thai has no spaces, so long runs
// are cut every few letters to keep the streaming visible.
func splitKeepSpaces(s string) []string {
	const maxRun = 6
	var out []string
	var cur []rune
	inSpace, run := false, 0
	for _, r := range s {
		space := unicode.IsSpace(r)
		if len(cur) > 0 && ((inSpace && !space) || (!space && run >= maxRun)) {
			out = append(out, string(cur))
			cur, run = cur[:0:0], 0
		}
		cur = append(cur, r)
		inSpace = space
		if !space {
			run++
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}
