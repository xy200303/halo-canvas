import type { APIRoute } from 'astro';
import { SITE_META } from '../shared/site-data';

const PAGES = ['/', '/features', '/download', '/changelog', '/privacy', '/terms'];

export const GET: APIRoute = () => {
  const urls = PAGES.map(
    (path) =>
      `  <url>\n    <loc>${SITE_META.siteUrl}${path}</loc>\n    <lastmod>${SITE_META.publishedDate}</lastmod>\n  </url>`,
  ).join('\n');

  const xml = `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls}\n</urlset>\n`;
  return new Response(xml, {
    headers: { 'Content-Type': 'application/xml; charset=utf-8' },
  });
};
