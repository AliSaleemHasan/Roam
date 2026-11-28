import './styles/landing.css';
import { mountCopyButtons } from './clipboard';

function init(): void {
  mountCopyButtons(document, navigator.clipboard);
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init);
} else {
  init();
}
