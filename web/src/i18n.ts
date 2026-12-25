// All interface text, in each language. Every language must have every key (checked by the type),
// so adding one means: a new entry in LANGS, a new block here, and its questions in suggestions.json.

export const LANGS = [
  { code: 'en', label: 'English' },
  { code: 'th', label: 'ไทย' },
] as const

export type Lang = (typeof LANGS)[number]['code']

const en = {
  title: 'Manual Assistant',
  subtitle: 'Clinic Appointment System (fictional) · answers cite the manual',
  language: 'Language',
  newChat: 'New chat',
  demoLabel: 'Demo:',
  demoNote:
    'answers quote the manual word for word instead of calling an AI model, so this page is free to run. The search and the numbered sources are real.',
  sourceLink: 'Source and eval results',
  introTitle: 'What can I ask?',
  intro:
    'This assistant knows one thing: the 21-topic manual of a made-up clinic booking system. Pick a question below or type your own, in English or Thai.',
  groups: {
    start: 'Getting started',
    patients: 'Patients',
    appointments: 'Appointments',
    frontdesk: 'Front desk and reminders',
    admin: 'Schedules, reports and settings',
    help: 'Errors and FAQ',
  },
  showExamples: 'Show example questions',
  hideExamples: 'Hide example questions',
  question: 'Question',
  placeholder: 'How do I cancel an appointment?',
  send: 'Send',
  stop: 'Stop',
  thinking: 'Searching the manual…',
  sources: 'Sources from the manual',
  source: (n: number, title: string, heading: string) => `Source ${n}: ${title}, ${heading}`,
  show: 'Show',
  hide: 'Hide',
  usage: (input: number, output: number) => `Last answer: ${input} input · ${output} output tokens`,
  cutOff: 'The answer was cut off because it hit the length limit.',
  offline: 'Cannot reach the server. Is "go run ." running in server/?',
  offlineDemo:
    'Cannot reach the server. The free demo sleeps when idle and can take a minute to wake up; try again shortly.',
}

export type Strings = typeof en

const th: Strings = {
  title: 'ผู้ช่วยตอบคำถามจากคู่มือ',
  subtitle: 'ระบบนัดหมายคลินิก (สมมติ) · ทุกคำตอบอ้างอิงคู่มือ',
  language: 'ภาษา',
  newChat: 'เริ่มใหม่',
  demoLabel: 'เดโม:',
  demoNote:
    'คำตอบยกข้อความจากคู่มือมาตรงๆ โดยไม่เรียกโมเดล AI จึงเปิดให้ลองได้ฟรี ส่วนการค้นหาและหมายเลขอ้างอิงเป็นของจริง',
  sourceLink: 'ดูโค้ดและผลการวัด',
  introTitle: 'ถามอะไรได้บ้าง',
  intro:
    'ผู้ช่วยนี้รู้เฉพาะเรื่องในคู่มือ 21 หัวข้อของระบบนัดหมายคลินิกสมมติ เลือกคำถามด้านล่างหรือพิมพ์เองได้ ทั้งภาษาไทยและอังกฤษ',
  groups: {
    start: 'เริ่มต้นใช้งาน',
    patients: 'ผู้ป่วย',
    appointments: 'นัดหมาย',
    frontdesk: 'เคาน์เตอร์และการแจ้งเตือน',
    admin: 'ตารางแพทย์ รายงาน และการตั้งค่า',
    help: 'ข้อผิดพลาดและคำถามที่พบบ่อย',
  },
  showExamples: 'ดูคำถามตัวอย่าง',
  hideExamples: 'ซ่อนคำถามตัวอย่าง',
  question: 'คำถาม',
  placeholder: 'ยกเลิกนัดยังไง',
  send: 'ส่ง',
  stop: 'หยุด',
  thinking: 'กำลังค้นคู่มือ…',
  sources: 'แหล่งอ้างอิงจากคู่มือ',
  source: (n, title, heading) => `แหล่งอ้างอิง ${n}: ${title}, ${heading}`,
  show: 'ดู',
  hide: 'ซ่อน',
  usage: (input, output) => `คำตอบล่าสุด: input ${input} · output ${output} token`,
  cutOff: 'คำตอบถูกตัดเพราะยาวเกินกำหนด',
  offline: 'ติดต่อเซิร์ฟเวอร์ไม่ได้ ตรวจว่ารัน "go run ." ในโฟลเดอร์ server/ แล้วหรือยัง',
  offlineDemo: 'ติดต่อเซิร์ฟเวอร์ไม่ได้ เดโมฟรีจะหลับเมื่อไม่มีคนใช้และใช้เวลาตื่นราวหนึ่งนาที ลองใหม่อีกครั้ง',
}

export const STRINGS: Record<Lang, Strings> = { en, th }

const STORAGE_KEY = 'lang'

// The visitor's last choice, otherwise Thai for Thai browsers and English for everyone else.
export function initialLang(): Lang {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (LANGS.some((l) => l.code === saved)) return saved as Lang
  } catch {
    // storage blocked: use the browser language
  }
  return navigator.language.toLowerCase().startsWith('th') ? 'th' : 'en'
}

export function saveLang(lang: Lang) {
  try {
    localStorage.setItem(STORAGE_KEY, lang)
  } catch {
    // storage blocked: the choice lasts until reload
  }
}
