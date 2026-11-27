# mchost

mchost installs the dedicated-server distribution of CurseForge-hosted Minecraft
modpacks. This glossary fixes the vocabulary the code and docs share.

## Language

**Modpack**:
A CurseForge project that bundles mods and configuration into a playable
Minecraft pack.
_Avoid_: pack, modpack project

**Modpack File**:
A single released archive of a **Modpack** that a player installs. It declares
whether a **Server Pack** is available for that release.
_Avoid_: client zip, pack file, version file

**Server Pack**:
The archive attached to a **Modpack File** that contains that release's
dedicated-server distribution.
_Avoid_: server zip, server file, server archive

**Additional File**:
The CurseForge container that carries a **Modpack File**'s extra downloads, of
which the **Server Pack** is one. It may also hold non-server extras.
_Avoid_: extra file, additional download

**Reference**:
The identifier a user supplies for a **Modpack**: a CurseForge URL, a slug, or a
numeric project id.
_Avoid_: input, target
