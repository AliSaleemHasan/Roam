import './styles/landing.css';
import { mountCopyButtons } from './clipboard';
import { mountHeroScene } from './hero-scene';

function init(): void {
  mountCopyButtons(document, navigator.clipboard);
  mountHeroScene(document);
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init);
} else {
  init();
}
