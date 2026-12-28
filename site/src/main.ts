import '@fontsource/plus-jakarta-sans/latin-400.css';
import '@fontsource/plus-jakarta-sans/latin-500.css';
import '@fontsource/plus-jakarta-sans/latin-600.css';
import '@fontsource/plus-jakarta-sans/latin-700.css';
import '@fontsource/plus-jakarta-sans/latin-800.css';
import '@fontsource/jetbrains-mono/latin-400.css';
import '@fontsource/jetbrains-mono/latin-600.css';
import './styles.css';

import { initTheme } from './theme';
import { initMenu } from './menu';
import { initTabs } from './tabs';
import { initCopyButtons } from './copy';
import { initDemoPhone } from './demoPhone';
import { initCountUp, initFlowPackets, initHeadingReveal, initHeadlineDecrypt, initJourney, initRedactionDemo } from './motion';

initTheme();
initMenu();
document.querySelectorAll<HTMLElement>('[data-tabs]').forEach(initTabs);
initCopyButtons();
initDemoPhone();
initRedactionDemo();
initFlowPackets();
initCountUp();
initHeadlineDecrypt();
initHeadingReveal();
initJourney();
