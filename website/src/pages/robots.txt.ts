import type { APIRoute } from 'astro';
import { SITE_META } from '../shared/site-data';

export const GET: APIRoute = () => {
  const body = `User-agent: *\nAllow: /\nDisallow: /console/\nDisallow: /api/\nSitemap: ${SITE_META.siteUrl}/sitemap.xml\n`;
  return new Response(body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  });
};
