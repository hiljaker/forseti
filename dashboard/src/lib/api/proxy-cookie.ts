// Proxy same-origin harus selalu menghasilkan cookie host-only. Backend tidak
// mengirim Domain, tetapi proxy tetap menghapus atribut Domain sebagai defense
// in depth agar cookie tidak bocor ke subdomain lain.
export function stripCookieDomain(cookie: string): string {
  return cookie
    .split(";")
    .map((part) => part.trim())
    .filter((part) => part.length > 0 && !part.toLowerCase().startsWith("domain="))
    .join("; ");
}
