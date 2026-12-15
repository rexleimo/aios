interface JsonLdProps {
  data: Record<string, unknown>[];
}

export function JsonLd({ data }: JsonLdProps) {
  return (
    <>
      {data.map((item, idx) => (
        <script
          key={idx}
          type="application/ld+json"
          dangerouslySetInnerHTML={{
            __html: JSON.stringify(item).replace(/</g, '\\u003c'),
          }}
        />
      ))}
    </>
  );
}
