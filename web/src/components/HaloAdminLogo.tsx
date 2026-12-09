interface HaloAdminLogoProps {
  size?: number;
}

/**
 * HaloCanvas (哈喽画布) Brand Mark — Operations Console Edition:
 * Studio Graphite tile housing an Optical Cobalt Solar Eclipse Halo
 * orbiting a luminous Floating Spatial Canvas prism.
 */
export function HaloAdminLogo({ size = 26 }: HaloAdminLogoProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      style={{ flexShrink: 0 }}
      aria-hidden="true"
    >
      <rect x="1" y="1" width="62" height="62" rx="15" fill="#13161F" stroke="#2B3142" strokeWidth="2" />
      <path
        d="M48.8 20.7A20.2 20.2 0 1 0 48.8 43.3A16 16 0 1 1 48.8 20.7Z"
        fill="#3B7BF6"
      />
      <path
        d="M36.6 22.6Q38.8 20.4 41 22.6L48.2 29.8Q50.4 32 48.2 34.2L41 41.4Q38.8 43.6 36.6 41.4L29.4 34.2Q27.2 32 29.4 29.8Z"
        fill="#F4F6FA"
      />
    </svg>
  );
}
