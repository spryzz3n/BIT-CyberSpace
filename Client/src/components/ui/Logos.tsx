import collegeLogo from '../../assets/college-logo.png'
import siteLogo from '../../assets/site-logo.webp'

// Always shown beside the site's name, so it needs no text of its own.
export function SiteLogo({ className = 'h-10 w-10' }: { className?: string }) {
  return <img src={siteLogo} alt="" className={`shrink-0 rounded-full ${className}`} />
}

export function CollegeLogo({ className = 'h-20' }: { className?: string }) {
  return <img src={collegeLogo} alt="Bannari Amman Institute of Technology" className={`w-auto object-contain ${className}`} />
}
