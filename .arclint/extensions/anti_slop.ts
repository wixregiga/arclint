import { defineRule, s, type Ctx } from "arclint";

interface CompiledTerm {
  raw: string;
  tokens: string[];
}

function normalizeRoot(root: string): string {
  const trimmed = root.replace(/^\/+/, "");
  return trimmed.endsWith("/") ? trimmed : `${trimmed}/`;
}

function folderSubunit(filePath: string, normalizedRoot: string): string {
  if (!filePath.startsWith(normalizedRoot)) {
    return "";
  }
  const remainder = filePath.slice(normalizedRoot.length);
  const parts = remainder.split("/");
  return parts.length >= 2 && parts[0].length > 0 ? parts[0] : "";
}

function tokenize(text: string): string[] {
  return text
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2")
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter((token) => token.length > 0);
}

function compileTerms(rawTerms: string[]): CompiledTerm[] {
  const compiled: CompiledTerm[] = [];
  for (const raw of rawTerms) {
    const tokens = tokenize(raw);
    if (tokens.length > 0) {
      compiled.push({ raw, tokens });
    }
  }
  return compiled;
}

function tokensMatchTerm(textTokens: string[], termTokens: string[]): boolean {
  if (termTokens.length === 0 || textTokens.length === 0) {
    return false;
  }
  if (termTokens.length === 1) {
    const target = termTokens[0];
    for (let i = 0; i < textTokens.length; i++) {
      if (textTokens[i] === target) {
        return true;
      }
      let joined = textTokens[i];
      for (let j = i + 1; j < textTokens.length && joined.length < target.length; j++) {
        joined += textTokens[j];
        if (joined === target) {
          return true;
        }
      }
    }
    return false;
  }
  for (let i = 0; i <= textTokens.length - termTokens.length; i++) {
    let allEqual = true;
    for (let j = 0; j < termTokens.length; j++) {
      if (textTokens[i + j] !== termTokens[j]) {
        allEqual = false;
        break;
      }
    }
    if (allEqual) {
      return true;
    }
  }
  return false;
}

function matchedTerm(text: string, compiled: CompiledTerm[]): string | undefined {
  const textTokens = tokenize(text);
  for (const entry of compiled) {
    if (tokensMatchTerm(textTokens, entry.tokens)) {
      return entry.raw;
    }
  }
  return undefined;
}

export default [
  defineRule({
    type: "adapter-folder-isolation",
    description: "Sibling adapter subfolders under a root cannot import each other",
    capability: "exact",
    params: s.object({
      root: s.string().describe("Directory prefix containing sibling adapter subfolders."),
      excludeFolders: s.array(s.string()).default([]).describe("Shared helper subfolders exempt from sibling isolation."),
    }),
    check(ctx: Ctx, params: Record<string, unknown>) {
      const root = normalizeRoot(String(params.root ?? ""));
      const excluded = new Set(
        Array.isArray(params.excludeFolders) ? params.excludeFolders.map((v) => String(v)) : [],
      );
      const files = ctx
        .files()
        .map((file) => file.path)
        .filter((filePath) => filePath.startsWith(root))
        .sort();

      for (const filePath of files) {
        const fromSub = folderSubunit(filePath, root);
        if (!fromSub || excluded.has(fromSub)) continue;
        const fromUnit = `${root}${fromSub}`;
        for (const imp of ctx.imports(filePath)) {
          if (imp.class !== "internal") continue;
          const target = imp.targetFile || (imp.targetDir ? `${imp.targetDir}/` : "");
          const toSub = folderSubunit(target, root);
          if (toSub && toSub !== fromSub && !excluded.has(toSub)) {
            const toUnit = `${root}${toSub}`;
            ctx.report({
              path: filePath,
              line: imp.line,
              message: `Adapter folder "${fromUnit}" cannot import sibling adapter folder "${toUnit}"`,
              fixHint: "Communicate through an application or domain port instead of coupling sibling adapters.",
            });
          }
        }
      }
    },
  }),

  defineRule({
    type: "no-adapter-vocabulary-leak",
    description: "Paths, declarations, and imports in core layers avoid adapter or vendor names",
    capability: "structural",
    params: s.object({
      terms: s.array(s.string()).describe("Adapter or vendor names forbidden in paths, declarations, and imports."),
    }),
    check(ctx: Ctx, params: Record<string, unknown>) {
      const rawTerms = Array.isArray(params.terms) ? params.terms.map((v) => String(v)) : [];
      const compiled = compileTerms(rawTerms);
      const files = ctx.files().map((file) => file.path).sort();

      for (const filePath of files) {
        const facts = ctx.facts(filePath);
        if (facts === null) continue;

        const pathHit = matchedTerm(filePath, compiled);
        if (pathHit !== undefined) {
          ctx.report({
            path: filePath,
            line: 1,
            message: `File path leaks adapter/vendor term "${pathHit}"; keep adapter names inside their outbound adapter folder`,
          });
        }

        if (facts.importsAvailable) {
          for (const imp of ctx.imports(filePath)) {
            const importHit = matchedTerm(imp.path, compiled);
            if (importHit !== undefined) {
              ctx.report({
                path: filePath,
                line: imp.line,
                message: `Import "${imp.path}" leaks adapter/vendor term "${importHit}"; move vendor dependencies behind a port`,
              });
            }
            if (imp.name && imp.name !== "_" && imp.name !== ".") {
              const aliasHit = matchedTerm(imp.name, compiled);
              if (aliasHit !== undefined) {
                ctx.report({
                  path: filePath,
                  line: imp.line,
                  message: `Import alias "${imp.name}" leaks adapter/vendor term "${aliasHit}"; keep vendor names inside outbound adapters`,
                });
              }
            }
          }
        }

        if (facts.declarationsAvailable) {
          for (const decl of facts.decls) {
            const declHit = matchedTerm(decl.name, compiled);
            if (declHit !== undefined) {
              ctx.report({
                path: filePath,
                line: decl.startLine,
                message: `Declaration "${decl.name}" leaks adapter/vendor term "${declHit}"; name core concepts for business capability`,
              });
            }
          }
        }
      }
    },
  }),

  defineRule({
    type: "no-adapter-vocabulary-in-domain",
    description: "Domain recording stays in ubiquitous business language without adapter or vendor names",
    capability: "structural",
    params: s.object({
      terms: s.array(s.string()).describe("Adapter or vendor names forbidden in the domain recording."),
    }),
    check(ctx: Ctx, params: Record<string, unknown>) {
      const rawTerms = Array.isArray(params.terms) ? params.terms.map((v) => String(v)) : [];
      const compiled = compileTerms(rawTerms);
      const domain = ctx.domain();
      if (!domain.source) return;

      const checkText = (label: string, text: string, line: number) => {
        const hit = matchedTerm(text, compiled);
        if (hit !== undefined) {
          ctx.report({
            path: domain.source,
            line: line > 0 ? line : 1,
            message: `Domain recording entry "${label}" mentions adapter/vendor term "${hit}"; keep domain model in business language only`,
          });
        }
      };

      if (domain.project) {
        checkText(`project ${domain.project}`, domain.project, 1);
      }
      if (domain.description) {
        checkText("project description", domain.description, domain.descriptionLine ?? 1);
      }
      for (const bound of domain.contexts) {
        checkText(`context ${bound.name}`, `${bound.name} ${bound.definition}`, bound.line);
        for (const agg of bound.aggregates) {
          checkText(
            `aggregate ${agg.name}`,
            `${agg.name} ${agg.definition} ${agg.identity} ${(agg.aliases ?? []).join(" ")} ${agg.repository ?? ""} ${agg.factory ?? ""}`,
            agg.line,
          );
          for (const ent of agg.entities) {
            checkText(
              `entity ${ent.name}`,
              `${ent.name} ${ent.definition} ${ent.identity ?? ""} ${(ent.aliases ?? []).join(" ")}`,
              ent.line,
            );
          }
          for (const inv of agg.invariants) {
            checkText(`invariant ${inv.key}`, `${inv.key} ${inv.statement}`, inv.line);
          }
          for (const asrt of agg.assertions) {
            checkText(`assertion ${asrt.key}`, `${asrt.key} ${asrt.on} ${asrt.statement}`, asrt.line);
          }
        }
        for (const vo of bound.valueObjects) {
          checkText(
            `value_object ${vo.name}`,
            `${vo.name} ${vo.definition} ${(vo.aliases ?? []).join(" ")}`,
            vo.line,
          );
          for (const inv of vo.invariants) {
            checkText(`invariant ${inv.key}`, `${inv.key} ${inv.statement}`, inv.line);
          }
        }
        for (const ev of bound.events) {
          checkText(`event ${ev.name}`, `${ev.name} ${ev.definition} ${ev.raisedBy ?? ""}`, ev.line);
        }
        for (const svc of bound.services) {
          checkText(`service ${svc.name}`, `${svc.name} ${svc.definition}`, svc.line);
          for (const asrt of svc.assertions) {
            checkText(`assertion ${asrt.key}`, `${asrt.key} ${asrt.on} ${asrt.statement}`, asrt.line);
          }
        }
        for (const spec of bound.specifications) {
          checkText(`specification ${spec.name}`, `${spec.name} ${spec.definition}`, spec.line);
        }
        for (const q of bound.questions) {
          checkText(`question ${q.key}`, `${q.key} ${q.text}`, q.line);
        }
      }

      for (const rel of domain.relations) {
        checkText(
          `relation ${rel.from} -> ${rel.to}`,
          `${rel.from} ${rel.to} ${rel.description ?? ""}`,
          rel.line,
        );
      }
    },
  }),

  defineRule({
    type: "context-folders-match-recording",
    description: "Ensure recorded bounded contexts and domain source folders stay in one-to-one alignment",
    capability: "structural",
    params: s.object({
      domainRoot: s.string().describe("Directory prefix containing bounded context folders."),
      ignoreDirs: s.array(s.string()).default(["tests"]).describe("Subdirectories under domainRoot ignored when matching contexts."),
      aliases: s.array(s.object({
        context: s.string(),
        folder: s.string(),
      })).default([]).describe("Explicit context-to-folder name mappings."),
      unfolderedContexts: s.array(s.string()).default([]).describe("Contexts temporarily exempt from owning a separate folder."),
    }),
    check(ctx: Ctx, params: Record<string, unknown>) {
      const domain = ctx.domain();
      if (!domain.source) {
        return;
      }

      const root = normalizeRoot(String(params.domainRoot ?? ""));
      const ignoreDirs = new Set(
        Array.isArray(params.ignoreDirs) ? params.ignoreDirs.map((v) => String(v)) : ["tests"],
      );
      const contextToFolder = new Map<string, string>();
      const aliasFolders = new Map<string, string>();
      if (Array.isArray(params.aliases)) {
        for (const entry of params.aliases as Array<{ context?: string; folder?: string }>) {
          if (entry.context && entry.folder) {
            const c = String(entry.context);
            const f = String(entry.folder);
            if (contextToFolder.has(c) && contextToFolder.get(c) !== f) {
              ctx.report({
                path: domain.source,
                line: 1,
                message: `Duplicate context alias for "${c}" pointing to both "${contextToFolder.get(c)}" and "${f}"`,
              });
            }
            if (aliasFolders.has(f) && aliasFolders.get(f) !== c) {
              ctx.report({
                path: domain.source,
                line: 1,
                message: `Duplicate folder alias "${f}" claimed by both "${aliasFolders.get(f)}" and "${c}"`,
              });
            }
            contextToFolder.set(c, f);
            aliasFolders.set(f, c);
          }
        }
      }
      const unfoldered = new Set(
        Array.isArray(params.unfolderedContexts) ? params.unfolderedContexts.map((v) => String(v)) : [],
      );

      const files = ctx.files().map((file) => file.path).sort();
      const dirsOnDisk = new Map<string, string>();

      for (const filePath of files) {
        if (!filePath.startsWith(root)) continue;
        const remainder = filePath.slice(root.length);
        const parts = remainder.split("/");
        if (parts.length < 2 || parts[0].length === 0) continue;
        const dirName = parts[0];
        if (ignoreDirs.has(dirName)) continue;
        if (!dirsOnDisk.has(dirName)) {
          dirsOnDisk.set(dirName, filePath);
        }
      }

      const expectedFolders = new Set<string>();
      const sortedContexts = [...domain.contexts].sort((a, b) => a.name.localeCompare(b.name));

      for (const bound of sortedContexts) {
        if (unfoldered.has(bound.name)) continue;
        const expectedDir = contextToFolder.get(bound.name) ?? bound.name;
        expectedFolders.add(expectedDir);
        if (!dirsOnDisk.has(expectedDir)) {
          ctx.report({
            path: domain.source,
            line: bound.line > 0 ? bound.line : 1,
            message: `Recorded context "${bound.name}" has no folder under "${root}${expectedDir}/"`,
            fixHint: `Create "${root}${expectedDir}/" or remove the unused context from ${domain.source}.`,
          });
        }
      }

      const sortedDirs = Array.from(dirsOnDisk.keys()).sort();
      for (const dirName of sortedDirs) {
        if (!expectedFolders.has(dirName)) {
          ctx.report({
            path: dirsOnDisk.get(dirName)!,
            line: 1,
            message: `Folder "${root}${dirName}/" does not match any recorded context in ${domain.source}`,
            fixHint: `Record bounded_context "${dirName}" via arclint domain define or move the folder into an existing context.`,
          });
        }
      }
    },
  }),
];
