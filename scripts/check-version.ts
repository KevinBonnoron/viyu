// Candidates use their tag at build time; VERSION always tracks the stable release.
const version = (await Bun.file(new URL('../VERSION', import.meta.url)).text()).trim();

if (!/^\d+\.\d+\.\d+$/.test(version)) {
  console.error(`VERSION '${version}' is not MAJOR.MINOR.PATCH`);
  process.exit(1);
}
console.log(`version ${version}`);
