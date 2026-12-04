/** A phone number for display. An unspaced +372 number gets grouped (`+372 5123 4567`); anything else is shown as given. */
export function formatPhone(phone: string): string {
  const m = /^\+372(\d{3,4})(\d{4})$/.exec(phone);
  return m ? `+372 ${m[1]} ${m[2]}` : phone;
}
