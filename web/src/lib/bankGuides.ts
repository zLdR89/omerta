export interface BankGuide {
  id: string;
  matchKeywords: string[];
  displayName: string;
  recommendedPsuType?: 'personal' | 'business' | 'both';
  de: {
    summary: string;
    tips: string[];
  };
  en: {
    summary: string;
    tips: string[];
  };
}

export const BANK_GUIDES: BankGuide[] = [
  {
    id: 'c24',
    matchKeywords: ['c24'],
    displayName: 'C24 Bank',
    recommendedPsuType: 'personal',
    de: {
      summary: 'Login per deutscher Handynummer im Format 01... (ohne +49) + 6-stelliger App-PIN.',
      tips: [
        'Mobilnummer mit führender Null eingeben (z. B. 01701234567 — kein +49 und keine Leerzeichen).',
        'Anschließend die 6-stellige C24-App-PIN eingeben und den Lesezugriff direkt in der C24-App freigeben.',
        'Pockets mit eigener IBAN können in derselben Einwilligung ausgewählt werden.',
      ],
    },
    en: {
      summary: 'Sign in with your German mobile number starting with 01... (without +49) + 6-digit app PIN.',
      tips: [
        'Enter your mobile number with a leading zero (e.g. 01701234567 — do not use +49 or spaces).',
        'Enter your 6-digit C24 app PIN and approve the read-only consent inside the C24 mobile app.',
        'Pockets with their own IBAN can be selected during the same consent flow.',
      ],
    },
  },
  {
    id: 'ing',
    matchKeywords: ['ing'],
    displayName: 'ING (DE)',
    recommendedPsuType: 'personal',
    de: {
      summary: '10-stellige Zugangsnummer + Internetbanking-PIN + Freigabe per ING Banking-to-go App.',
      tips: [
        'Girokonto und Extra-Konto (Tagesgeld) erscheinen gemeinsam in der Kontoauswahl.',
        'Freigabe per appTAN in der ING App bestätigen; PSD2-Consent gilt bis zu 180 Tage.',
      ],
    },
    en: {
      summary: '10-digit Zugangsnummer + Internetbanking PIN + approval in the ING Banking-to-go app.',
      tips: [
        'Checking (Girokonto) and savings (Extra-Konto) accounts appear together in the consent selector.',
        'Approve via appTAN in the ING app; PSD2 consent typically lasts up to 180 days.',
      ],
    },
  },
  {
    id: 'dkb',
    matchKeywords: ['dkb', 'deutsche kreditbank'],
    displayName: 'DKB',
    recommendedPsuType: 'personal',
    de: {
      summary: 'DKB-Anmeldename + Passwort + Freigabe in der neuen DKB-App.',
      tips: [
        'Falls mehrere Konten oder Visa-Karten bestehen, im Consent-Screen alle gewünschten Konten markieren.',
        'Bei aktiviertem TAN2go ggf. auf die aktuelle DKB-App umstellen.',
      ],
    },
    en: {
      summary: 'DKB username + password + approval in the current DKB app.',
      tips: [
        'Select all desired checking and Visa card accounts during the bank consent screen.',
        'Use the current DKB app for Strong Customer Authentication (SCA).',
      ],
    },
  },
  {
    id: 'revolut',
    matchKeywords: ['revolut'],
    displayName: 'Revolut (Personal & Business)',
    recommendedPsuType: 'both',
    de: {
      summary: 'Wichtig: Vor der Verknüpfung den passenden Kontotyp (Personal vs. Business / psu_type) wählen!',
      tips: [
        'Für private Revolut-Konten: PSU-Typ "Personal" wählen.',
        'Für Revolut Business: zwingend PSU-Typ "Business" wählen und idealerweise in einem Business-Workspace verknüpfen.',
        'Multi-Währungs-Unterkonten (EUR, USD, GBP) werden separat mit exakter Währung synchronisiert.',
      ],
    },
    en: {
      summary: 'Important: Select the matching account type (Personal vs. Business / psu_type) before linking!',
      tips: [
        'For private Revolut accounts: choose PSU type "Personal".',
        'For Revolut Business: switch PSU type to "Business" and link inside your Business workspace.',
        'Multi-currency pockets (EUR, USD, GBP) sync with their native ISO-4217 currencies.',
      ],
    },
  },
  {
    id: 'sparkasse',
    matchKeywords: ['sparkasse', 's-broker', 'kreissparkasse', 'stadtsparkasse'],
    displayName: 'Sparkasse',
    recommendedPsuType: 'both',
    de: {
      summary: 'Regionale Sparkasse nach Stadt oder BLZ suchen; Login mit Anmeldename/Legitimations-ID + pushTAN.',
      tips: [
        'In der Suche den genauen Ortsnamen oder die BLZ deiner Sparkasse eingeben.',
        'Anmeldename oder 16-stellige Legitimations-ID + Online-Banking-PIN eingeben und per S-pushTAN/chipTAN freigeben.',
      ],
    },
    en: {
      summary: 'Search your local Sparkasse by city or BLZ; sign in with username/Legitimations-ID + pushTAN.',
      tips: [
        'Filter the bank list by your exact local city name or bank routing code (BLZ).',
        'Approve read-only access with S-pushTAN or chipTAN.',
      ],
    },
  },
  {
    id: 'volksbank',
    matchKeywords: ['volksbank', 'raiffeisen', 'sparda', 'psd bank', 'vr-bank', 'vr bank'],
    displayName: 'Volksbank / Raiffeisenbank',
    recommendedPsuType: 'both',
    de: {
      summary: 'Lokale Genossenschaftsbank wählen; Login mit VR-NetKey/Alias + PIN + VR SecureGo plus.',
      tips: [
        'Nach dem Namen deiner regionalen Volksbank oder Raiffeisenbank filtern.',
        'Anmeldung mit VR-NetKey oder Alias und Freigabe per VR SecureGo plus App.',
      ],
    },
    en: {
      summary: 'Pick your local cooperative bank; sign in with VR-NetKey/Alias + PIN + VR SecureGo plus.',
      tips: [
        'Search by your regional Volksbank or Raiffeisenbank branch name.',
        'Approve read-only AIS access via the VR SecureGo plus app.',
      ],
    },
  },
  {
    id: 'trade_republic',
    matchKeywords: ['trade republic'],
    displayName: 'Trade Republic',
    recommendedPsuType: 'personal',
    de: {
      summary: 'Hinweis: PSD2-Bankzugriff erfordert ein aktiviertes Trade Republic Girokonto (eigene DE-IBAN).',
      tips: [
        'Nur das Verrechnungs-/Girokonto (Cash & Kartenzahlungen) ist über EU PSD2 AIS abrufbar.',
        'Wertpapier-Depotpositionen (ETFs/Aktien) folgen bewusst erst in Phase 2.5.',
      ],
    },
    en: {
      summary: 'Note: PSD2 Open Banking access requires an activated Trade Republic Girokonto (DE IBAN).',
      tips: [
        'EU PSD2 AIS covers the cash/checking ledger and card transactions only.',
        'Brokerage portfolio holdings (ETFs/stocks) are intentionally scheduled for Phase 2.5.',
      ],
    },
  },
  {
    id: 'paypal',
    matchKeywords: ['paypal'],
    displayName: 'PayPal (EU)',
    recommendedPsuType: 'both',
    de: {
      summary: 'Land auf LU (Luxemburg) stellen — PayPal Europe wird als Luxemburger Bank über PSD2 angebunden.',
      tips: [
        'In der Länderauswahl oben LU wählen und die Bankliste laden, dann nach PayPal suchen.',
        'Anmeldung erfolgt direkt per PayPal-Login + 2FA; Konten werden über die E-Mail-Identität statt einer IBAN erkannt.',
      ],
    },
    en: {
      summary: 'Switch country to LU (Luxembourg) — PayPal Europe connects via PSD2 as a Luxembourg bank.',
      tips: [
        'Pick LU in the country selector, load banks, and search for PayPal.',
        'Sign in via PayPal OAuth + 2FA; accounts are matched via account identity instead of an IBAN.',
      ],
    },
  },
  {
    id: 'openbank',
    matchKeywords: ['openbank', 'zinia', 'amazon visa'],
    displayName: 'Openbank (nicht Amazon Visa)',
    recommendedPsuType: 'personal',
    de: {
      summary: 'Wichtig: Gilt nur für reguläre Openbank-Giro-/Tagesgeldkonten (openbank.de), NICHT für die Amazon Visa!',
      tips: [
        'Die Amazon Visa läuft über Openbank Pay (ehem. Zinia, kunden.openbankpay.com) — nutze dafür den Bereich „Amazon Visa (Openbank Pay)“ direkt unten auf dieser Seite.',
        'Zugangsdaten der Amazon Visa (E-Mail + 4-stelliger Code) funktionieren im regulären Openbank-PSD2-Login nicht.',
      ],
    },
    en: {
      summary: 'Important: Works only for regular Openbank retail accounts (openbank.de/es), NOT for the German Amazon Visa!',
      tips: [
        'Amazon Visa runs on Openbank Pay (formerly Zinia, kunden.openbankpay.com) — use the dedicated "Amazon Visa (Openbank Pay)" portal sync section below on this page.',
        'Amazon Visa credentials (email + 4-digit passcode) will not work on the regular Openbank PSD2 login.',
      ],
    },
  },
];

export function matchBankGuide(bankName: string): BankGuide | undefined {
  const lower = bankName.toLowerCase();
  return BANK_GUIDES.find((g) => g.matchKeywords.some((kw) => lower.includes(kw)));
}
