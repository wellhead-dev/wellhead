const measure = () => {
  const script = document.createElement('script');
  script.type = 'module';
  script.src = 'https://static.cloudflareinsights.com/beacon.min.js';
  script.dataset.cfBeacon = JSON.stringify({ token: 'cd53ebf930b746129befffcd173d727a' });
  document.head.append(script);
};

addEventListener('load', () => setTimeout(measure, 1000), { once: true });
