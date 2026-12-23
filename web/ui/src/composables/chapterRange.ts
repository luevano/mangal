// a chapter selector typed by hand (the server's: client/selector): a comma separated list of
// 5, v2:5 (a volume's), 5-6, 11- and -10
const number = String.raw`(?:v\d+(?:\.\d+)?:)?\d+(?:\.\d+)?`
const part = new RegExp(`^(?:${number}|${number}-(?:${number})?|-${number})$`, 'i')

export const validChapters = (s: string) =>
  s.split(',').every((p) => part.test(p.replace(/\s/g, '')))
