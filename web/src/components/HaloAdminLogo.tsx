interface HaloAdminLogoProps {
  size?: number;
}

/**
 * HaloCanvas (哈喽画布) Brand Mark — references external /logo.svg in web/public/logo.svg.
 */
export function HaloAdminLogo({ size = 26 }: HaloAdminLogoProps) {
  return (
    <img
      src={`${import.meta.env.BASE_URL}logo.svg`}
      width={size}
      height={size}
      alt=""
      draggable={false}
      style={{ width: size, height: size, flexShrink: 0, objectFit: 'contain' }}
      aria-hidden="true"
    />
  );
}
