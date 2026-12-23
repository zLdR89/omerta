/** What moving an account or a connection to another workspace changes. */
export const moveEn = {
  title: 'Move {name}',
  preview: 'What changes',
  moved: '{n} bookings move along.',
  categorized: '{n} of them keep their category, matched by name.',
  created: 'New categories in the target: {names}.',
  contracts: '{n} bookings lose their contract. Contracts stay in the old workspace.',
  persons: 'The person of the account and its bookings is cleared.',
  transfers: '{n} internal transfers count as income or spending again, because their other side is in the other workspace.',
  shares: '{n} people lose access: shares of a moved account end.',
  links: '{n} linked sources are split off.',
  connection: 'The bank connection moves along and is encrypted again.',
};

export const moveDe: typeof moveEn = {
  title: '{name} verschieben',
  preview: 'Was sich ändert',
  moved: '{n} Buchungen ziehen mit um.',
  categorized: '{n} davon behalten ihre Kategorie, zugeordnet nach Namen.',
  created: 'Neue Kategorien im Ziel: {names}.',
  contracts: '{n} Buchungen verlieren ihren Vertrag. Verträge bleiben im alten Workspace.',
  persons: 'Die Person am Konto und an seinen Buchungen wird entfernt.',
  transfers: '{n} interne Umbuchungen zählen wieder als Einnahme oder Ausgabe, weil ihre Gegenseite im anderen Workspace liegt.',
  shares: '{n} Personen verlieren den Zugriff: Freigaben eines verschobenen Kontos enden.',
  links: '{n} verknüpfte Quellen werden getrennt.',
  connection: 'Die Bankverbindung zieht mit um und wird neu verschlüsselt.',
};
